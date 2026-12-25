"""Downloads neutral photos with skin and faces to /data/neutral, to look for false alarms of the
image model: neutral.py

They come from COCO val2017 and are chosen by their captions. Only photos with a free license are
taken: CC BY, CC BY-SA or no known restrictions."""

import io
import json
import re
import zipfile
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
from urllib.request import urlopen

ANNOTATIONS = "http://images.cocodataset.org/annotations/annotations_trainval2017.zip"
FREE = {4, 5, 7, 8}  # numbers of the licenses in the file
PEOPLE = r"\b(man|men|woman|women|person|people|player|surfer|lady|guy|boy|girl)"
GROUPS = {  # the first group that fits
    "beach": rf"{PEOPLE}.*\b(beach|bikini|swimsuit|shirtless|swim|surf|ocean)|\b(bikini|swimsuit|shirtless)",
    "face": rf"\b(close[- ]?up|closeup|face|selfie|portrait|smiling)\b.*{PEOPLE}|{PEOPLE}.*\b(face|smiling|selfie|tie)\b",
    "sport": rf"{PEOPLE}.*\b(tennis|baseball|soccer|skateboard|ski|snowboard|frisbee|playing)",
}
EACH = 150

folder = Path("/data/neutral")
folder.mkdir(parents=True, exist_ok=True)
with urlopen(ANNOTATIONS) as answer, zipfile.ZipFile(io.BytesIO(answer.read())) as archive:
    data = json.loads(archive.read("annotations/captions_val2017.json"))
captions = {}
for row in data["annotations"]:
    captions.setdefault(row["image_id"], []).append(row["caption"].lower())

chosen = {name: [] for name in GROUPS}
for image in sorted(data["images"], key=lambda image: image["id"]):
    if image["license"] not in FREE:
        continue
    for name, pattern in GROUPS.items():
        # Two of the five people who described the photo must agree.
        if sum(bool(re.search(pattern, text)) for text in captions[image["id"]]) >= 2:
            chosen[name].append(image)
            break


def fetch(task):
    name, image = task
    with urlopen(image["coco_url"]) as answer:
        (folder / f"{name}-{image['id']}.jpg").write_bytes(answer.read())


tasks = [(name, image) for name, images in chosen.items() for image in images[:EACH]]
with ThreadPoolExecutor(4) as pool:
    list(pool.map(fetch, tasks))
for license in data["licenses"]:
    print(license["id"], license["name"])
for name, images in chosen.items():
    print(name, min(len(images), EACH), "of", len(images))
