"""Compares vectors from Go with PyTorch and Transformers: reference.py texts.txt vectors.vec [count]"""

import json
import sys

import numpy as np
import torch
from transformers import AutoModel, AutoTokenizer

PREFIX = {"intfloat/multilingual-e5-small": "query: "}

texts = open(sys.argv[1], encoding="utf-8").read().split("\n")[:-1]
with open(sys.argv[2], "rb") as file:
    header = json.loads(file.readline())
    vectors = np.frombuffer(file.read(), dtype="<f4").reshape(header["rows"], header["width"])
count = int(sys.argv[3]) if len(sys.argv) > 3 else 500
chosen = range(0, len(texts), max(len(texts) // count, 1))

name, revision = header["model"], header["revision"]
tokenizer = AutoTokenizer.from_pretrained(name, revision=revision)
model = AutoModel.from_pretrained(name, revision=revision).eval()
worst = 1.0
with torch.no_grad():
    for i in chosen:
        # One text at a time, so there is no padding here at all.
        tokens = tokenizer(PREFIX.get(name, "") + texts[i], return_tensors="pt", truncation=True, max_length=512)
        vector = model(**tokens).last_hidden_state[0].mean(dim=0).numpy()
        worst = min(worst, float(vector @ vectors[i] / np.linalg.norm(vector)))
print(f"{name} {header['precision']}: {len(chosen)} texts, the smallest cosine with the reference is {worst:.6f}")
