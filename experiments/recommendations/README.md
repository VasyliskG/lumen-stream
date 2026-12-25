# Offline evaluation of recommendations

One command measures any recommendation method on open data. The methods are in `backend/internal/recommendation`, the same code that the platform will use; the evaluation is `backend/cmd/receval`. Popularity is the lower limit that every other method must beat.

## Result

MovieLens 32M, 198,979 users, K = 10. Mean over users and its 95 % confidence interval:

| Method | Precision@10 | Recall@10 | NDCG@10 | Coverage of the catalog |
| --- | --- | --- | --- | --- |
| `popular` | 0.0551 (0.0547-0.0556) | 0.0529 (0.0523-0.0535) | 0.0713 (0.0706-0.0719) | 0.30 % (262 films) |
| `popular-recent` | 0.0703 (0.0698-0.0707) | 0.0772 (0.0764-0.0779) | 0.0942 (0.0935-0.0948) | 1.21 % (1060 films) |

| `item-based` | 0.0923 (0.0917-0.0929) | 0.0994 (0.0987-0.1003) | 0.1261 (0.1253-0.1269) | 3.00 % (2631 films) |
| `item-based-content` | **0.0946** (0.0940-0.0952) | **0.1022** (0.1014-0.1030) | **0.1293** (0.1285-0.1301) | 3.25 % (2846 films) |

The full numbers are in [`results/`](results). `popular-recent` is the stricter lower limit, and both item-based methods beat it in every column: with genres NDCG is 37 % higher. Most of this comes from common users; genres add 2.5 %.

Users with a small history, at most 10 known positives (15,946 users):

| Method | Precision@10 | Recall@10 | NDCG@10 |
| --- | --- | --- | --- |
| `popular` | 0.0135 | 0.0882 | 0.0501 |
| `popular-recent` | 0.0238 | 0.1545 | 0.0911 |
| `item-based` | 0.0266 | 0.1715 | 0.1086 |
| `item-based-content` | 0.0270 | 0.1749 | 0.1106 |

Here the gain is smaller, 21 % of NDCG, because there is less to compare with. Recall is higher than for all users only because these users have one or two test items.

## Data

[MovieLens 32M](https://grouplens.org/datasets/movielens/32m/): 32,000,204 ratings of 87,585 films by 200,948 users, 1995-2023. GroupLens recommends it for new research and does not change it. `ml-latest-small` has the same format and is only for development: it changes with time, so its numbers are not results.

| | |
| --- | --- |
| Archive | `ml-32m.zip`, 238,950,008 bytes |
| MD5 from GroupLens | `d472be332d4daa821edc399621853b57` |
| SHA-256, also in every result | `e4a68655d7386b8f95f2f2424b2ff975dfdd15ffd59e0d864a14dca43e99d6ee` |

The data is not in this repository. Its README allows research use under these conditions: name the source in publications, do not suggest that the University of Minnesota or GroupLens endorses the work, pass the data on only under the same conditions, and ask for permission before any commercial use. The source:

> F. Maxwell Harper and Joseph A. Konstan. 2015. The MovieLens Datasets: History and Context. ACM Transactions on Interactive Intelligent Systems (TiiS) 5, 4: 19:1-19:19. <https://doi.org/10.1145/2827872>

## Protocol

1. A **positive** interaction is a rating of 4 or more.
2. The ratings of every user are ordered by time. The last 20 % of the positive ones, rounded down, are the **test**. The boundary is just before the first of them; everything earlier is known.
3. A user needs at least **5 positives**, the smallest number that gives one test item. 1969 users (1.0 %) have fewer and are not evaluated. Their positives stay in the training part, because the platform would know them too.
4. **Equal times** are common in MovieLens: for 34,429 users (17 %) the last item before the boundary and the first one after it have the same second. Such items are ordered by a fixed hash of the user and the film. The order of the file would go by film number and put newer films into the test more often.
5. **Training** is the positive interactions before the boundary: 12,830,740, against 3,107,491 in the test. A method gets only these and, for every user, the list of seen items and the time of the last rating before the boundary. The code of the methods has no access to the test.
6. **Candidates** are the whole catalog, not a sample of random negatives: a sample distorts the comparison of methods. Everything that the user rated before the boundary is removed, low ratings too, in the same way for all methods. A film rated low after the boundary stays a candidate and counts as a miss.
7. **Metrics** at K = 10, relevance is binary:
   - Precision: hits / 10, also when the list is shorter.
   - Recall: hits / all test items of the user.
   - NDCG: a hit on place *i* gives 1 / log2(*i* + 1); the sum is divided by the best possible one for min(10, test items).
   - Coverage: the share of the catalog that at least one user got.
8. **Confidence interval**: bootstrap over users, 1000 resamples, seed 30, percentiles 2.5 and 97.5. All methods get the same resamples.

The command stops with an error if a method returns more than 10 items, a repeated, seen or unknown one.

## Methods

- `popular`: the number of positive interactions in the training part, for everyone the same list without the seen films.
- `popular-recent`: the same number, but only for the 30 full days before the day of the request; empty places are filled from `popular`. Every user has an own boundary, so there is no common "last month". In the evaluation the request comes at the time of the last known rating of the user, on the platform it will be the current time. The length of 30 days was chosen before the first run and not tuned, because tuning on the test would make the result too good.

- `item-based`: "who liked this also liked that". The films similar to those that the user liked get the sum of the similarities; empty places are filled from `popular-recent`.
- `item-based-content`: the same, but common genres also make films similar.

Equal counts are ordered by film number.

### Similarity

For films *a* and *b* with *n(a)* and *n(b)* users, *c* of them common, and genres *G(a)* and *G(b)*:

```text
users(a, b)   = c / sqrt(n(a) * n(b)) * c / (c + shrinkage),  0 when c < 2
genres(a, b)  = |G(a) and G(b)| / |G(a) or G(b)|
similarity    = (1 - weight) * users + weight * genres
score(u, b)   = sum of similarity(a, b) over the films a that u liked, if b is among the neighbours of a
```

- The first factor is the cosine of two sets of users. Its denominator is the correction for popularity: without it a film that everyone has seen would be similar to everything. Sarwar, Karypis, Konstan, Riedl. 2001. Item-based collaborative filtering recommendation algorithms. WWW '01, 285-295. <https://doi.org/10.1145/371920.372071>
- The sum over the neighbours of the liked films is from Deshpande, Karypis. 2004. Item-based top-N recommendation algorithms. ACM TOIS 22, 1: 143-177. <https://doi.org/10.1145/963770.963776>
- The second factor lowers a similarity that few users support. Koren. 2008. Factorization meets the neighborhood. KDD '08, 426-434. <https://doi.org/10.1145/1401890.1401944>
- Genres are compared with the Jaccard index. On the platform tags and the category take their place.

Every film keeps its best neighbours; equal ones are ordered by popularity and then by number. All counts are whole numbers and every sum has a fixed order, so the number of threads changes nothing.

**A user with thousands of ratings.** The work grows with the square of the history, so only the latest 500 positives of a user make films similar. In the training part the longest history has 4420. The limit touches 1327 users (0.7 %) and drops 2.3 % of the interactions and 19 % of the pairs. It does not make the result worse: on the validation part NDCG is 0.1264 with the limit and 0.1260 without it. The recommendations for such a user still use the whole history.

### Choice of parameters

The parameters were chosen without the test. `-validation` removes the test part of every user and splits the rest once more by the same rule, the last 20 % of positives. `scripts/tune.sh` tries the grid there and writes [`results/tuning.tsv`](results/tuning.tsv); the test was run after the choice was made.

| Parameter | Tried | Chosen |
| --- | --- | --- |
| Neighbours | 50, 100, 200, 400, 800 | 800 |
| Shrinkage | 0, 5, 20, 100 | 0 |
| Weight of genres | 0, 0.02, 0.05, 0.1, 0.2, 0.3, 0.4, 0.5, 0.7 | 0.05 |
| Limit of one user | fixed at 500, not tuned | 500 |

First neighbours and shrinkage were chosen without genres, then the weight for the best pair, so not every combination was tried.

- 800 is the edge of the grid. 1600 neighbours gave only 0.0003-0.0005 more, but took 3.4 GB of memory instead of 2.3.
- Shrinkage does not help here: a pair needs two common users anyway, and the films of MovieLens have many.
- A large weight is harmful: from 0.4 the method is not much better than `popular-recent` or worse, because thousands of films have exactly the same genres.

The platform uses other values, 30 neighbours, shrinkage 20 and weight 0.3, see `backend/internal/recommendation/updater.go`. They are **not** measured by this experiment: a young site has a few viewers per video, so common viewers are mostly chance, and tags tell more than twenty genres. They were chosen by looking at the lists of the demo videos and should be measured again when there are real views.

## How to repeat

Linux with Go, 250 MB of disk and 2.5 GB of free memory. From the root of the repository:

```bash
experiments/recommendations/scripts/fetch.sh      # downloads and checks ml-32m.zip
cd backend
for method in popular popular-recent item-based item-based-content; do
  go run ./cmd/receval -data ../experiments/recommendations/data/ml-32m.zip \
    -method "$method" -json "../experiments/recommendations/results/$method.json"
done
git diff --exit-code ../experiments/recommendations/results    # nothing changed
../experiments/recommendations/scripts/tune.sh                 # the choice of parameters, about 7 minutes and 5 GB of memory
```

The archive is read without unpacking. The result does not depend on `-threads`: runs of `item-based` with 1, 4 and 8 threads and of `item-based-content` with 4 and 8 gave the same files. For development use `fetch.sh ml-latest-small`.

On an Intel Core Ultra 7 255H (virtual machine, 8 virtual cores):

| Method | Total | Reading and splitting | Peak memory |
| --- | --- | --- | --- |
| `popular` | 12 s | 11 s | 849 MiB |
| `popular-recent` | 13 s | 11 s | 1150 MiB |
| `item-based` | 16 s | 9 s | 1481 MiB |
| `item-based-content` | 26 s | 9 s | 2494 MiB |

## Limits

- **The boundary is different for every user**, so the training part has events of other people that are later than the test of this user. `popular` counts them, although a real site could not know them at that time. `popular-recent` looks only at the days before the request, but fills empty places from `popular`. The item-based methods also learn from later events of other people, so a part of their advantage over `popular-recent` can come from there.
- **MovieLens has ratings of films, not views of videos.** The result compares methods with each other and does not predict the quality on the platform.
- A film without a rating is not proof of dislike, so a good recommendation can count as a miss. Users with fewer than 10 test items cannot get a precision of 1 even from a perfect method.
- All users of the set rated at least 20 films. The result says nothing about guests and new users.
- The time is the moment of the rating, not of watching, and people often rate many films in one session.
- The order of equal times is a choice. Ordering them by film number instead changes no metric in the table by more than 0.0005.
- The interval shows only the chance in the choice of users, not the choice of the data set, the boundary or the threshold of 4.
