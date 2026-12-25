# Offline evaluation of recommendations

One command measures any recommendation method on open data. The methods are in `backend/internal/recommendation`, the same code that the platform will use; the evaluation is `backend/cmd/receval`. The first method is popularity: the lower limit that every next method must beat.

## Result

MovieLens 32M, 198,979 users, K = 10. Mean over users and its 95 % confidence interval:

| Method | Precision@10 | Recall@10 | NDCG@10 | Coverage of the catalog |
| --- | --- | --- | --- | --- |
| `popular` | 0.0551 (0.0547-0.0556) | 0.0529 (0.0523-0.0535) | 0.0713 (0.0706-0.0719) | 0.30 % (262 films) |
| `popular-recent` | 0.0703 (0.0698-0.0707) | 0.0772 (0.0764-0.0779) | 0.0942 (0.0935-0.0948) | 1.21 % (1060 films) |

The full numbers are in [`results/`](results). `popular-recent` is better in every column, so it is the stricter lower limit.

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

Equal counts are ordered by film number.

## How to repeat

Linux with Go, 250 MB of disk and 1.2 GB of free memory. From the root of the repository:

```bash
experiments/recommendations/scripts/fetch.sh      # downloads and checks ml-32m.zip
cd backend
for method in popular popular-recent; do
  go run ./cmd/receval -data ../experiments/recommendations/data/ml-32m.zip \
    -method "$method" -json "../experiments/recommendations/results/$method.json"
done
git diff --exit-code ../experiments/recommendations/results    # nothing changed
```

The archive is read without unpacking. The result does not depend on `-threads`: runs with 1, 3 and 8 threads gave the same files. For development use `fetch.sh ml-latest-small`.

On an Intel Core Ultra 7 255H (virtual machine, 8 virtual cores):

| Method | Total | Reading and splitting | Peak memory |
| --- | --- | --- | --- |
| `popular` | 12 s | 11 s | 849 MiB |
| `popular-recent` | 13 s | 11 s | 1150 MiB |

## Limits

- **The boundary is different for every user**, so the training part has events of other people that are later than the test of this user. `popular` counts them, although a real site could not know them at that time. `popular-recent` looks only at the days before the request, but fills empty places from `popular`.
- **MovieLens has ratings of films, not views of videos.** The result compares methods with each other and does not predict the quality on the platform.
- A film without a rating is not proof of dislike, so a good recommendation can count as a miss. Users with fewer than 10 test items cannot get a precision of 1 even from a perfect method.
- All users of the set rated at least 20 films. The result says nothing about guests and new users.
- The time is the moment of the rating, not of watching, and people often rate many films in one session.
- The order of equal times is a choice. Ordering them by film number instead changes no metric in the table by more than 0.0005.
- The interval shows only the chance in the choice of users, not the choice of the data set, the boundary or the threshold of 4.
