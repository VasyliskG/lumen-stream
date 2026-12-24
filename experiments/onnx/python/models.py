"""Pinned models and data. A revision is a commit in the Hugging Face repository."""

from huggingface_hub import hf_hub_download, snapshot_download

TEXT_MODELS = {
    "text": ("ukr-detect/ukr-toxicity-classifier", "a12b21a8a8fc3acf78017bd041c636cbf9052aad"),
    "text2": ("dardem/xlm-roberta-base-uk-toxicity", "df92262b2f0a8640ca9188785ff3768221dba7e0"),
}
IMAGE_MODEL = ("Falconsai/nsfw_image_detection", "96cb0d0342c7afb80cab76ecc58b265fa44da256")
DATASET = ("ukr-detect/ukr-toxicity-dataset", "7ce81eef25ddd22ecdff4848c6aef738dfee0a0e")
# Tweets with labels made by keywords; the model "text" was trained on them.
SEMINATURAL = ("ukr-detect/ukr-toxicity-dataset-seminatural", "7bcf2bd89898dd5a3d5576f44f0e1bea975205ee")
# Telegram comments and reviews of 2022-2024, MIT. They have no labels of toxicity.
COMMENTS = ("YShynkarov/COSMUS", "2dceb004aa758e56a4d073d9122f8adbd9f3db3c")

# Only what is loaded: the repositories also hold optimizer states and pickles.
FILES = ["config.json", "model.safetensors", "tokenizer*.json", "special_tokens_map.json", "preprocessor_config.json"]


def fetch(model):
    repo, revision = model
    return snapshot_download(repo, revision=revision, allow_patterns=FILES)


def fetch_dataset():
    repo, revision = DATASET
    return hf_hub_download(repo, "train.tsv", repo_type="dataset", revision=revision)


def fetch_comments():
    repo, revision = COMMENTS
    return hf_hub_download(repo, "COSMUS dataset.parquet", repo_type="dataset", revision=revision)
