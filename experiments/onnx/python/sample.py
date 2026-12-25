"""Writes texts for manual labelling: sample.py. Labels that a person has already given
come from labels.csv, which keeps only hashes of the texts. The answers of the models are not used
and not shown, otherwise the labels would repeat them."""

import csv
import hashlib
import random
import re
from pathlib import Path

import pyarrow.parquet as parquet
from huggingface_hub import hf_hub_download

import texts
from models import COMMENTS, SEMINATURAL, fetch_comments

OUT = Path("/data/labelling.csv")
LABELS = Path(__file__).with_name("labels.csv")
SEED = 38
MIN_CHARS, MAX_CHARS = 10, 200
# Rough comments are rare, so a plain random sample would hold too few toxic texts to
# measure recall. The first group is chosen by words, the other two by the sentiment
# that people gave. The share of toxic texts in the file therefore says nothing about
# real comments.
ROUGH, NEGATIVE, OTHER = 150, 150, 100
ROUGH_WORDS = re.compile(
    r"\b(дурн|дурен|дурак|дебіл|дебил|ідіот|идиот|кретин|тупи|тупо|мраз|твар[иью]|падл|сволот|гнид|вирод|урод|довбо|долбо|лох|"
    r"хуй|хує|хуї|хуя|нахуй|пизд|їба|єба|еба|заїб|заеб|бля|сук[аио]|сучк|гівн|говн|лайн|курв|жоп|срак|срат|чмо|підар|пидор|підор|"
    r"шльонд|шлюх|козел|козл|свин|баран|щур|кацап|москал|русн|здохн|сдохн|нікчем|покидьк|недоум|придур)", re.IGNORECASE)


def key(text):
    """The text without links, names, punctuation and case, to find near copies."""
    return re.sub(r"\W+", "", re.sub(r"https?://\S+|pic\.twitter\S+|@\w+", "", text)).lower()


def label(text, labels):
    return labels.get(hashlib.sha256(text.encode()).hexdigest()[:16], "")


def training_texts():
    known = {key(text) for text, _ in texts.dataset()}
    repo, revision = SEMINATURAL
    for split in ("train", "validation", "test"):
        path = hf_hub_download(repo, f"data/{split}-00000-of-00001.parquet", repo_type="dataset", revision=revision)
        known |= {key(text) for text in parquet.read_table(path, columns=["text"]).column("text").to_pylist()}
    return known


rows = parquet.read_table(fetch_comments()).to_pylist()
known = training_texts()
groups = {"rough": [], "negative": [], "other": []}
seen, copies = set(), 0
for row in rows:
    text = " ".join(row["document_content"].split())
    if row["language"] != "ua" or not MIN_CHARS <= len(text) <= MAX_CHARS or not key(text) or key(text) in seen:
        continue
    seen.add(key(text))
    if key(text) in known:
        copies += 1
        continue
    group = "rough" if ROUGH_WORDS.search(text) else "negative" if row["annotator_sentiment"] == "negative" else "other"
    groups[group].append(text)

random.seed(SEED)
chosen = []
for group, count in (("rough", ROUGH), ("negative", NEGATIVE), ("other", OTHER)):
    chosen += random.sample(groups[group], min(count, len(groups[group])))
random.shuffle(chosen)
if OUT.exists():
    raise SystemExit(f"{OUT} exists and may hold labels, move it away first")
with LABELS.open(encoding="utf-8", newline="") as file:
    labels = {row["sha256"]: row["toxic"] for row in csv.DictReader(file)}
with OUT.open("w", encoding="utf-8-sig", newline="") as file:  # the mark helps spreadsheets
    writer = csv.writer(file)
    writer.writerow(["toxic", "text"])
    writer.writerows([label(text, labels), text] for text in chosen)
print(f"{COMMENTS[0]}: {len(rows)} texts, {len(seen)} fit, {copies} of them are in the training sets")
print({group: len(items) for group, items in groups.items()}, "->", OUT, len(chosen))
