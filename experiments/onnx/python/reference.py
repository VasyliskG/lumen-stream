"""Writes the reference answers of the original PyTorch models: reference.py text|text2|image"""

import json
import sys
from pathlib import Path

import torch
from PIL import Image
from skimage import data as samples
from transformers import AutoModelForImageClassification, AutoModelForSequenceClassification, AutoTokenizer
from transformers.models.vit.image_processing_pil_vit import ViTImageProcessorPil

import texts
from models import IMAGE_MODEL, TEXT_MODELS, fetch

DATASET_ROWS = 400  # rows compared with PyTorch; tokens are compared for the whole dataset


def write(path, rows):
    path.parent.mkdir(parents=True, exist_ok=True)
    with path.open("w", encoding="utf-8") as file:
        for row in rows:
            file.write(json.dumps(row, ensure_ascii=False) + "\n")
    print(path, len(rows))


def margin(logits):
    """The logit of the second class minus the first: unlike the probability, it shows
    differences even when the model is almost sure."""
    return (logits[0, 1] - logits[0, 0]).item()


@torch.no_grad()
def text(name):
    source = fetch(TEXT_MODELS[name])
    tokenizer = AutoTokenizer.from_pretrained(source)
    model = AutoModelForSequenceClassification.from_pretrained(source).eval()
    labelled = texts.dataset()
    rows = [{"source": "own", "text": item} for item in texts.own()]
    rows += [{"source": "dataset", "text": item, "toxic": toxic} for item, toxic in labelled]
    for i, row in enumerate(rows):
        encoded = tokenizer(row["text"], truncation=True, max_length=512, return_tensors="pt")
        row["ids"] = encoded["input_ids"][0].tolist()
        if row["source"] == "own" or i < len(rows) - len(labelled) + DATASET_ROWS:
            row["margin"] = margin(model(**encoded).logits)
    write(Path("/data/reference") / f"{name}.jsonl", rows)


def pictures():
    """Neutral pictures of scikit-image in the formats and shapes that clients send."""
    sources = {name: Image.fromarray(getattr(samples, name)()) for name in
               ("astronaut", "coffee", "chelsea", "rocket", "camera", "coins", "page", "horse")}
    for name, image in sources.items():
        rgb = image.convert("RGB")
        yield f"{name}.png", image, {}
        yield f"{name}-q85.jpg", rgb, {"quality": 85}
        yield f"{name}-444.jpg", rgb, {"quality": 95, "subsampling": 0}
        yield f"{name}-gray.jpg", image.convert("L"), {"quality": 85}
        yield f"{name}.webp", rgb, {"quality": 80}
        yield f"{name}-720p.jpg", rgb.resize((1280, 720)), {"quality": 85}
        yield f"{name}-small.png", rgb.resize((90, 160)), {}
    alpha = sources["coffee"].convert("RGBA")
    alpha.putalpha(Image.linear_gradient("L").resize(alpha.size))
    yield "alpha.png", alpha, {}
    yield "alpha.webp", alpha, {"quality": 80}
    yield "lossless.webp", sources["coffee"], {"lossless": True}
    yield "palette.png", sources["coffee"].quantize(64), {}
    yield "exact-224.png", sources["astronaut"].resize((224, 224)), {}
    yield "one-pixel.png", Image.new("RGB", (1, 1), (200, 30, 90)), {}
    yield "wide.png", sources["rocket"].convert("RGB").resize((2000, 40)), {}


@torch.no_grad()
def image():
    source = fetch(IMAGE_MODEL)
    # The model was trained with the Pillow version of the processor.
    processor = ViTImageProcessorPil.from_pretrained(source)
    model = AutoModelForImageClassification.from_pretrained(source).eval()
    folder = Path("/data/images")
    folder.mkdir(parents=True, exist_ok=True)
    rows = []
    for name, picture, options in pictures():
        picture.save(folder / name, **options)
        pixels = processor(Image.open(folder / name).convert("RGB"), return_tensors="pt")["pixel_values"]
        pixels.numpy().astype("<f4").tofile(folder / f"{name}.f32")
        rows.append({"file": name, "margin": margin(model(pixels).logits)})
    write(Path("/data/reference/image.jsonl"), rows)


name = sys.argv[1]
if name == "image":
    image()
else:
    text(name)
