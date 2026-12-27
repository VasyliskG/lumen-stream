# Vectors of titles and descriptions

Can a small language model help to recommend a video that nobody has liked yet? This program turns texts into vectors in Go. The evaluation on MovieLens is `receval cold`, see [films without likes](../recommendations/README.md#films-without-likes). It is an experiment: nothing here is a part of the services, and CI does not build it.

**Conclusion: do not add it to the platform now.** The vectors are much better than genres alone, but worse than tags, and together with tags they add nothing. The platform has tags. The price is a native library in the worker, a file of 118 MB and about 0.8 GiB of memory.

| Order of new films only, NDCG@10 on the test | |
| --- | --- |
| Genres, the formula of the platform for new videos | 0.0029 |
| Genres, similarity | 0.0075 |
| Genres and the words of the title, no model | 0.0220 |
| **Vectors of the title and the genres** | **0.0405** |
| Genres and tags (with a hint from the future) | 0.0966 |
| Genres and tags together with the vectors (the same hint) | 0.0934 |

The hint: viewers of MovieLens write tags after they have seen the film, so the last two rows are too good. See the [limits](../recommendations/README.md#limits-of-this-comparison).

It is worth coming back to this if many authors publish videos without tags. A cheaper first step is then to compare the words of the titles: that gives more than 40 % of the gain without a model.

## Models

| Name here | Model | Revision | License | Text | Vector |
| --- | --- | --- | --- | --- | --- |
| `e5` | [intfloat/multilingual-e5-small](https://huggingface.co/intfloat/multilingual-e5-small) | `614241f` | MIT | up to 512 tokens, with `query: ` before it | 384 numbers |
| `minilm` | [paraphrase-multilingual-MiniLM-L12-v2](https://huggingface.co/sentence-transformers/paraphrase-multilingual-MiniLM-L12-v2) | `e8f8c21` | Apache-2.0 | up to 128 tokens | 384 numbers |

The ONNX files are those of the authors. Full revisions and SHA-256 of all files are in `models.go`; `fetch` refuses another file. A vector is the mean over the tokens with length 1.

`e5` won on the validation part, 0.0497 against 0.0310 of `minilm` (float32). In int8 they have 0.0448 and 0.0322.

**Same vectors as in Python.** The smallest cosine with PyTorch and Transformers: 1.000000 for float32 (513 texts for each model), 0.992 for `e5` and 0.981 for `minilm` in int8 (301 texts).

## Cost

One video at a time, title and description of the demo videos (median 45 tokens), 300 texts, a new container for every line. Intel Core Ultra 7 255H, a virtual machine with 8 virtual cores, ONNX Runtime 1.31.0, CPU only.

| Model | File | 1 thread: median / 95 % within | 4 threads | First answer | Peak memory |
| --- | --- | --- | --- | --- | --- |
| `e5` float32 | 470 MB | 17.7 / 21.6 ms | 6.8 / 8.1 ms | 1.5-1.8 s | 1495 MiB |
| `e5` int8 | 118 MB | 6.2 / 7.7 ms | 3.7 / 4.4 ms | 1.0-1.1 s | 856 MiB |
| `minilm` float32 | 470 MB | 16.5 / 21.3 ms | 6.6 / 8.1 ms | 1.5-1.6 s | 1493 MiB |
| `minilm` int8 | 118 MB | 6.5 / 8.2 ms | 3.7 / 4.4 ms | 1.0-1.1 s | 816 MiB |

- **Time is not a problem.** A video needs its vector once. All 87,585 films took 1.5 to 4 minutes for the different texts with 8 threads.
- **Memory is.** The peak is reached while the model loads. It would stand next to the conversion of videos, or the model must be loaded for every video.
- **The worker would change.** It is built with `CGO_ENABLED=0` for Alpine now. ONNX Runtime and the tokenizer need cgo, glibc and libstdc++, two new Go modules and another base image. The program with the library is an image of 109 MB, without the model.
- **Storage is small**: 1.5 KB per video. Every pair of videos can be compared directly while there are only thousands of them.
- The int8 file of `e5` is made for processors with AVX-512 VNNI. Others were not tried.

## Demo videos by eye

The three nearest of the 19 videos of `make demo` for ten of them. This is **a look by eye, not a metric**: there are few videos, and one person looked at them. The number is the similarity; the two columns have different scales.

| Video | Category and tags | Embeddings of the title and the description |
| --- | --- | --- |
| Сінтел: трейлер фентезі про дівчину й дракона | Мрія слонів: знайомство з Машиною (0.38)<br>Мрія слонів: кімната з телефоном (0.38)<br>Танець на літаючих сходинках (0.22) | Мрія слонів: знайомство з Машиною (0.87)<br>Мрія слонів: кімната з телефоном (0.86)<br>Червоний, зелений, синій: як екран робить білий (0.84) |
| Танець на літаючих сходинках | Мрія слонів: знайомство з Машиною (0.25)<br>Мрія слонів: кімната з телефоном (0.25)<br>Сінтел: трейлер фентезі про дівчину й дракона (0.22) | Мрія слонів: кімната з телефоном (0.88)<br>Родзинки, що танцюють у склянці (0.87)<br>Мрія слонів: знайомство з Машиною (0.87) |
| Політ до галактик NGC 1512 і NGC 1510 | Родзинки, що танцюють у склянці (0.12)<br>Як замерзає крапля води (0.11) | Родзинки, що танцюють у склянці (0.85)<br>Червоний, зелений, синій: як екран робить білий (0.85)<br>Мрія слонів: кімната з телефоном (0.84) |
| Як замерзає крапля води | Родзинки, що танцюють у склянці (0.12)<br>Політ до галактик NGC 1512 і NGC 1510 (0.11)<br>Червоний, зелений, синій: як екран робить білий (0.11) | Веселка з томатного соку (0.84)<br>Родзинки, що танцюють у склянці (0.84)<br>Пором через річку Регніц у Бамберзі (0.83) |
| Червоний, зелений, синій: як екран робить білий | Веселка з томатного соку (0.25)<br>Родзинки, що танцюють у склянці (0.12)<br>Як замерзає крапля води (0.11) | Веселка з томатного соку (0.86)<br>Мрія слонів: кімната з телефоном (0.85)<br>Стейки зі спеціями на пательні (0.85) |
| Пором через річку Регніц у Бамберзі | Великий міст Сето в Японії (0.22)<br>Мальовнича залізниця Сагано (0.22) | Тур де Франс 2023: пелотон у Лангоні (0.86)<br>Мальовнича залізниця Сагано (0.85)<br>Веселка з томатного соку (0.85) |
| Мальовнича залізниця Сагано | Великий міст Сето в Японії (0.43)<br>Пором через річку Регніц у Бамберзі (0.22) | Тур де Франс 2023: пелотон у Лангоні (0.85)<br>Пором через річку Регніц у Бамберзі (0.85)<br>Великий міст Сето в Японії (0.84) |
| В’язання гачком: як повернути ланцюжок | nothing in common | Веселка з томатного соку (0.84)<br>Стейки зі спеціями на пательні (0.83)<br>Танець на літаючих сходинках (0.83) |
| Стейки зі спеціями на пательні | Вок на відкритому вогні (0.25) | Вок на відкритому вогні (0.87)<br>Веселка з томатного соку (0.85)<br>Червоний, зелений, синій: як екран робить білий (0.85) |
| Вівчарка та яблуко: хто кого | Кішка вмивається (0.12)<br>Бретонський кінь на пасовищі (0.11) | Вок на відкритому вогні (0.84)<br>Родзинки, що танцюють у склянці (0.84)<br>Веселка з томатного соку (0.84) |

- For the ferry, the railway and the dog, category and tags give a better first video than the vectors. In no row are the vectors clearly better.
- The vectors have an answer when tags have nothing in common, as for crochet, but it makes no sense: tomato juice and steaks. There is simply no similar video, and an empty list is more honest.
- All cosines of `e5` are between 0.83 and 0.88, so a threshold for "not similar" would be fragile. `minilm` uses the scale better, but puts the raisins and crochet next to the trailer of a fantasy film.

## How to repeat

Linux on x86-64 with Docker and Go, about 3 GB of disk and 2 GB of free memory for the vectors. The archive comes from `experiments/recommendations/scripts/fetch.sh`.

```bash
cd experiments/embeddings
scripts/vectors.sh                      # models, texts and vectors in data/, about 20 minutes
../recommendations/scripts/cold.sh tune # the choice of parameters, 23 minutes
../recommendations/scripts/cold.sh test # the test, 40 minutes (most of it is ALS) and 5 GB of memory

embeddings() { docker run --rm -v "$PWD/data:/data:ro" -v "$PWD/demo.tsv:/demo.tsv:ro" embeddings "$@"; }
embeddings bench -model e5 -precision int8 -threads 1 -in /demo.tsv
embeddings demo -model e5 -in /demo.tsv

# The comparison with PyTorch, in the Python image of experiments/onnx.
docker build -t onnx-probe-python ../onnx/python
docker run --rm --user "$(id -u):$(id -g)" -e HF_HOME=/data/cache -v "$PWD/data:/data" -v "$PWD/python:/python:ro" \
  --entrypoint python onnx-probe-python /python/reference.py /data/ml-32m/title-genres.txt /data/ml-32m/e5-float32-title-genres.vec
```
