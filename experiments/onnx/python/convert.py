"""Converts one model to ONNX and makes an int8 copy: convert.py text|text2|image"""

import json
import sys
from pathlib import Path

import torch
from onnxruntime.quantization import QuantType, quantize_dynamic
from transformers import AutoModelForImageClassification, AutoModelForSequenceClassification

from models import IMAGE_MODEL, TEXT_MODELS, fetch

name = sys.argv[1]
out = Path("/data") / name
out.mkdir(parents=True, exist_ok=True)

if name == "image":
    source = fetch(IMAGE_MODEL)
    model = AutoModelForImageClassification.from_pretrained(source, attn_implementation="eager")
    args = (torch.zeros(1, 3, 224, 224),)
    inputs = ["pixel_values"]
    axes = {"pixel_values": {0: "batch"}, "logits": {0: "batch"}}
else:
    source = fetch(TEXT_MODELS[name])
    model = AutoModelForSequenceClassification.from_pretrained(source, attn_implementation="eager")
    args = (torch.full((1, 8), 5), torch.ones(1, 8, dtype=torch.long))
    inputs = ["input_ids", "attention_mask"]
    axes = {key: {0: "batch", 1: "sequence"} for key in inputs} | {"logits": {0: "batch"}}
    # The file asks to pad every text to 512 tokens. Transformers ignores that, but
    # the Go library obeys, and short texts would cost as much as the longest.
    tokenizer = json.loads((Path(source) / "tokenizer.json").read_text(encoding="utf-8"))
    tokenizer["padding"] = None
    (out / "tokenizer.json").write_text(json.dumps(tokenizer, ensure_ascii=False), encoding="utf-8")


class Logits(torch.nn.Module):
    """Leaves only the logits, because the exporter cannot return a ModelOutput."""

    def __init__(self, inner):
        super().__init__()
        self.inner = inner

    def forward(self, *values):
        return self.inner(**dict(zip(inputs, values))).logits


with torch.no_grad():
    torch.onnx.export(Logits(model.eval()), args, str(out / "float32.onnx"), input_names=inputs,
                      output_names=["logits"], dynamic_axes=axes, opset_version=17, dynamo=False)

# The convolution of the image model stays float32: it is one small layer, and
# its integer version is slow on CPUs.
quantize_dynamic(out / "float32.onnx", out / "int8.onnx", weight_type=QuantType.QInt8, per_channel=True,
                 op_types_to_quantize=["MatMul", "Gather"])
for file in sorted(out.iterdir()):
    print(f"{file.name}: {file.stat().st_size / 1e6:.0f} MB")
