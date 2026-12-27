# Offline evaluation of recommendations

One command measures any recommendation method on open data. The methods of the platform are in `backend/internal/recommendation`, the same code that the site runs; the evaluation is `backend/cmd/receval`. ALS is only for comparison, so its code is there too. Popularity is the lower limit that every other method must beat.

## Result

MovieLens 32M, 198,979 users, K = 10. Mean over users and its 95 % confidence interval:

| Method | Precision@10 | Recall@10 | NDCG@10 | Coverage of the catalog | Diversity |
| --- | --- | --- | --- | --- | --- |
| `popular` | 0.0551 (0.0547-0.0556) | 0.0529 (0.0523-0.0535) | 0.0713 (0.0706-0.0719) | 0.30 % (262 films) | 0.795 |
| `popular-recent` | 0.0703 (0.0698-0.0707) | 0.0772 (0.0764-0.0779) | 0.0942 (0.0935-0.0948) | 1.21 % (1060 films) | 0.793 |
| `item-based` | 0.0923 (0.0917-0.0929) | 0.0994 (0.0986-0.1003) | 0.1261 (0.1253-0.1269) | 3.00 % (2631 films) | 0.783 |
| `item-based-content` | 0.0946 (0.0940-0.0952) | 0.1022 (0.1014-0.1030) | 0.1293 (0.1285-0.1300) | **3.25 %** (2846 films) | 0.749 |
| `als` | **0.1162** (0.1155-0.1168) | **0.1253** (0.1244-0.1261) | **0.1561** (0.1553-0.1569) | 2.00 % (1754 films) | 0.759 |

The full numbers are in [`results/`](results). **ALS is the most accurate method**: its NDCG is 21 % higher than that of `item-based-content`. It recommends fewer different films.

The difference between two methods is measured on the same users, so its interval is much narrower than the two separate ones:

| Difference of NDCG@10 | All users | At most 10 known positives |
| --- | --- | --- |
| `popular-recent` - `popular` | +0.0229 (0.0224 to 0.0235) | +0.0410 (0.0383 to 0.0438) |
| `item-based` - `popular-recent` | +0.0320 (0.0313 to 0.0326) | +0.0175 (0.0143 to 0.0209) |
| `item-based-content` - `item-based` | +0.0031 (0.0029 to 0.0033) | +0.0020 (0.0010 to 0.0031) |
| `als` - `item-based-content` | +0.0269 (0.0263 to 0.0275) | +0.0212 (0.0186 to 0.0237) |

No interval has zero, so none of the differences is a chance in the choice of users. The one from genres is real but small, 2.5 %.

Users with a small history, at most 10 known positives (15,946 users):

| Method | Precision@10 | Recall@10 | NDCG@10 |
| --- | --- | --- | --- |
| `popular` | 0.0135 | 0.0882 | 0.0501 |
| `popular-recent` | 0.0238 | 0.1545 | 0.0911 |
| `item-based` | 0.0265 | 0.1715 | 0.1086 |
| `item-based-content` | 0.0270 | 0.1749 | 0.1106 |
| `als` | **0.0337** | **0.2187** | **0.1318** |

Recall is higher than for all users only because these users have one or two test items.

### One date for all users

Above, every user has an own boundary, so the methods also learn from later events of other people. This is the main weakness of the protocol. The second split has one boundary for everyone, 2018-09-29: training is before it, the test is after it, and the request comes at this moment. Nothing was chosen on this split.

| Method | Precision@10 | Recall@10 | NDCG@10 | Coverage | Diversity |
| --- | --- | --- | --- | --- | --- |
| `popular` | 0.0959 | 0.0278 | 0.1087 (0.1048-0.1129) | 0.36 % | 0.797 |
| `popular-recent` | 0.1389 | 0.0502 | 0.1567 (0.1522-0.1614) | 0.25 % | 0.765 |
| `item-based` | 0.1409 | 0.0430 | 0.1614 (0.1563-0.1667) | 0.89 % | 0.785 |
| `item-based-content` | 0.1441 | 0.0439 | 0.1646 (0.1595-0.1699) | 1.00 % | 0.752 |
| `als` | **0.1728** | **0.0555** | **0.1963** (0.1907-0.2020) | **1.62 %** | 0.759 |

| Difference | NDCG@10 | Recall@10 |
| --- | --- | --- |
| `item-based` - `popular-recent` | +0.0047 (0.0010 to 0.0091) | -0.0072 (-0.0099 to -0.0046) |
| `item-based-content` - `popular-recent` | +0.0079 (0.0039 to 0.0123) | -0.0063 (-0.0090 to -0.0035) |
| `als` - `popular-recent` | +0.0396 (0.0348 to 0.0447) | +0.0053 (0.0023 to 0.0084) |
| `als` - `item-based-content` | +0.0317 (0.0286 to 0.0348) | +0.0116 (0.0097 to 0.0136) |

- **By NDCG and precision the order of the methods is the same**, and the advantage of ALS over the item-based method stays, 19 %.
- **The advantage of the item-based methods over `popular-recent` almost disappears**: 5 % instead of 37 % for `item-based-content`, and by recall they are worse. So the first table is too kind to them. Later events of other people are a likely reason, but not the only possible one: here the users are different too.
- Only 7543 users have at least 4 positives before the date and one after it. Most people use MovieLens for a short time, so these are mostly loyal users with long histories, and the numbers of the two splits must not be compared directly, only the order.
- Only 203 of them have a small history. There `popular-recent` is the best (NDCG 0.312), and ALS (0.267) is worse than it by 0.045 (0.008 to 0.085). This group is too small and too special for a general rule, but it does not confirm the advantage of ALS for new users.

### Cost

The whole run on an Intel Core Ultra 7 255H (virtual machine, 8 virtual cores):

| | `popular-recent` | `item-based` | `item-based-content` | `als` |
| --- | --- | --- | --- | --- |
| Training | 0.1 s | 2.9 s | 12 s | **28 min** |
| One answer, median / 99 % within | under 0.01 ms | 0.05 / 0.5 ms | 0.06 / 0.5 ms | 1.1 / 3.5 ms |
| Peak memory with the data | 1313 MiB | 1546 MiB | 2330 MiB | 2042 MiB |
| New like of a viewer | does not matter | counts at once | counts at once | counts at once, one system of equations |
| New video without likes | no | no | yes, by genres after the next training | no |
| Why is it recommended | popular | similar to a liked one | similar to a liked one | no simple answer |

### Why the platform uses the item-based method

ALS is better in this experiment, and the difference is clear on both splits. The platform still uses `item-based-content`, for reasons that these metrics do not show:

- A young site has few likes, and most videos have none. ALS knows nothing about a video without likes, while tags and the category work from the first hour. The table above does not show this, because MovieLens has many ratings; [films without likes](#films-without-likes) are measured separately.
- The same table of neighbours gives both the feed and the block "similar videos", and every recommendation has a reason that can be shown and checked.
- The similarities are counted every hour in one thread next to the conversion of videos. The training of ALS with the chosen parameters takes 140 times longer.

The price of this choice is accuracy. When the site has enough views, ALS is the first candidate to replace the method, and it should then be compared on the views of the site. Fewer factors and steps make it cheaper: on the validation part 64 factors and 10 steps give 0.1422 instead of 0.1474, still more than 0.1290 of `item-based-content`.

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
   - Diversity: 1 - the Jaccard index of the genres, the mean over all pairs in the list and then over users. Films without genres do not count.
8. **Confidence interval**: bootstrap over users, 1000 resamples, seed 30, percentiles 2.5 and 97.5. All methods get the same resamples. For a **difference** the scores of the two methods are subtracted for every user first, and the resamples are made of these differences.
9. **The split by date** changes only the boundary. It is the first midnight (UTC) that leaves at most 20 % of all positives after it, so nobody picked the date by hand. A user needs at least 4 positives before it and 1 after it, the same smallest history as in point 3. The 30 days of `popular-recent` end at this date.

The command stops with an error if a method returns more than 10 items, a repeated, seen or unknown one.

## Methods

- `popular`: the number of positive interactions in the training part, for everyone the same list without the seen films.
- `popular-recent`: the same number, but only for the 30 full days before the day of the request; empty places are filled from `popular`. Every user has an own boundary, so there is no common "last month". In the evaluation the request comes at the time of the last known rating of the user, on the platform it will be the current time. The length of 30 days was chosen before the first run and not tuned, because tuning on the test would make the result too good.
- `item-based`: "who liked this also liked that". The films similar to those that the user liked get the sum of the similarities; empty places are filled from `popular-recent`.
- `item-based-content`: the same, but common genres also make films similar.

- `als`: a matrix factorization, see [below](#als). Empty places are filled from `popular-recent`.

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

### ALS

Alternating least squares for implicit feedback: Hu, Koren, Volinsky. 2008. Collaborative Filtering for Implicit Feedback Datasets. ICDM '08, 263-272. <https://doi.org/10.1109/ICDM.2008.22>

Every user *u* and film *i* get a vector, *x(u)* and *y(i)*, and the score is their product. The vectors minimize

```text
sum over all u, i of c(u, i) * (p(u, i) - x(u) * y(i))^2 + regularization * (sum |x|^2 + sum |y|^2)
p = 1, c = 1 + weight   for a positive interaction in the training part
p = 0, c = 1            for everything else
```

- While the films are fixed, the best vector of every user is the solution of a system of linear equations, and the other way round. One step solves the users and then the films, so the loss can only go down; the command prints it after every step.
- The vector of the viewer is solved at the moment of the request from the liked films. So a new like and a new viewer need no new training, a new film does.
- The first vectors are random with the fixed seed 35. Sums have a fixed order, so the number of threads changes nothing.
- The search for the best ten films goes from the longest vectors to the shortest and stops when no film that is left can get into the list. It finds the same films as a full search.
- The tests compare the solution with the full formula of the paper solved by elimination, the result of the training with a minimum known from a formula, and the loss with the sum over all pairs.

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

ALS got the same number of tries, 28, on the same validation part. `scripts/tune-als.sh` writes [`results/tuning-als.tsv`](results/tuning-als.tsv).

| Parameter of ALS | Tried | Chosen |
| --- | --- | --- |
| Regularization | 10, 30, 100, 300, 1000 | 300 |
| Weight | 5, 10, 20, 40 | 5 |
| Factors | 16, 32, 64, 128, 256 | 256 |
| Steps | 5, 10, 15, 20, 30 | 30 |

First regularization and weight were chosen together with 64 factors and 10 steps, then the factors, then the steps. Weight, factors and steps are at the edge of the grid, so ALS could be a little better still; the grid was not extended, to keep the effort equal. The last doublings give little: 256 factors 0.0009 more than 128, and 30 steps 0.0004 more than 10.

The platform uses other values, 30 neighbours, shrinkage 20 and weight 0.3, see `backend/internal/recommendation/updater.go`. They are **not** measured by this experiment: a young site has a few viewers per video, so common viewers are mostly chance, and tags tell more than twenty genres. They were chosen by looking at the lists of the demo videos and should be measured again when there are real views.

## Films without likes

A new video has no likes, so only its description can help. Are vectors of a language model better for this than genres and tags? The vectors come from [`experiments/embeddings`](../embeddings/README.md), the evaluation is `receval cold`.

**Yes against genres, no against tags. The platform does not need the model now**: it has tags, and the vectors add nothing to them. The costs and the conclusion are [there](../embeddings/README.md).

The data and the boundaries of the users are the same as above. One film of ten, 8724 of 87,585, is **new**: it was chosen by a fixed hash, and all its 1,505,436 positives were taken out of the training, so no method knows them, also not popularity and ALS. A new film that the user rated before the boundary is still not recommended.

### In which order to show new films

Only new films are candidates, and only new films of the test count as hits. 123,134 users have such a film; the other 75,845 are left out.

| Method | Precision@10 | Recall@10 | NDCG@10 |
| --- | --- | --- | --- |
| `random` | 0.0003 | 0.0011 | 0.0006 (0.0006-0.0007) |
| `genres-topics` | 0.0013 | 0.0056 | 0.0029 (0.0028-0.0031) |
| `genres` | 0.0033 | 0.0111 | 0.0075 (0.0072-0.0077) |
| `genres+words` | 0.0078 | 0.0343 | 0.0220 (0.0215-0.0226) |
| `embeddings` | **0.0141** | **0.0597** | **0.0405** (0.0397-0.0412) |
| `genres+embeddings` | 0.0137 | 0.0586 | 0.0394 (0.0387-0.0401) |

With the tags of MovieLens, which have **a hint from the future**: viewers write them after they have seen the film, often years later, and popular films have more of them.

| Method | Precision@10 | Recall@10 | NDCG@10 |
| --- | --- | --- | --- |
| `tags-topics` | 0.0284 | 0.1325 | 0.0904 (0.0892-0.0915) |
| `tags` | 0.0315 | **0.1378** | **0.0966** (0.0954-0.0977) |
| `tags+embeddings` | 0.0309 | 0.1305 | 0.0934 (0.0923-0.0945) |
| `embeddings-tags` | **0.0324** | 0.1299 | 0.0920 (0.0909-0.0931) |

| Difference of NDCG@10 on the same users | |
| --- | --- |
| `embeddings` - `genres` | +0.0330 (0.0323 to 0.0337) |
| `embeddings` - `genres+words` | +0.0185 (0.0178 to 0.0191) |
| `genres+embeddings` - `embeddings` | -0.0011 (-0.0014 to -0.0007) |
| `tags` - `genres` | +0.0891 (0.0879 to 0.0902) |
| `tags+embeddings` - `tags` | -0.0032 (-0.0039 to -0.0024) |
| `embeddings-tags` - `tags` | -0.0045 (-0.0055 to -0.0035) |

- The vectors are five times better than the genres. A part of this, 44 %, comes also from equal words in the titles, without any model. The best number of neighbours is only 3, so what helps is mostly one very close film, for example another part of a series.
- Without the genres in the text the vectors have 0.0237. With the year they have 0.0465, but videos of the platform have no year of release in the title.
- The formula that orders new videos on the platform, `genres-topics`, is the weakest one after chance when it has only genres. With tags it is close to the best.

### Do new films get into the common list

The whole catalog is the list of candidates, for all 198,979 users. The content is blended with common viewers.

| Method | NDCG@10 | Difference from `item-based-content` | New films in 10,000 lists |
| --- | --- | --- | --- |
| `popular-recent` | 0.0910 | | 0 |
| `item-based-content` | 0.1242 | | 0 |
| the same with the parameters of the platform | 0.1031 | -0.0211 (-0.0217 to -0.0205) | 0.8 |
| with `genres` | 0.1242 | +0.0000 (-0.0001 to 0.0001) | 0 |
| with `genres+words` | 0.1243 | +0.0001 (-0.0000 to 0.0003) | 0 |
| with `embeddings` | 0.1242 | +0.0000 (-0.0002 to 0.0002) | 0.1 |
| with `genres+embeddings` | 0.1246 | +0.0005 (0.0003 to 0.0007) | 0.1 |
| with `tags` (hint) | 0.1280 | +0.0038 (0.0035 to 0.0041) | 1.9 |
| with `tags+embeddings` (hint) | 0.1280 | +0.0039 (0.0036 to 0.0042) | 4.4 |
| `als` | **0.1484** | +0.0242 (0.0237 to 0.0248) | 0 |

- **No method brings new films into the ten.** Films with many common viewers always have a higher sum. So a new video needs an own place in the feed, which the platform has, and better content alone does not replace it.
- ALS never recommends a new film, as expected: the film has no vector. It is still the best for all the others.
- `item-based-content` and `genres` are the same method, once from the code of the platform and once from this experiment. The difference comes only from the order of equal films.

### Methods

- `genres-topics`, `tags-topics`: how the feed orders new videos. Every genre weighs as much as the number of liked films that have it, and a film gets the sum.
- `genres`, `genres+words`, `tags`: the Jaccard index between a liked and a new film. Every liked film adds its similarity to its nearest new films. Words are those of the title; tags are the 15 most frequent ones of the film, the limit of one video on the platform, together with the genres.
- `embeddings`: the same sum with the cosine of two vectors. The text is "title. genres"; the title has no year, because MovieLens adds it and authors of videos do not. The mean of all vectors is subtracted first, and a negative cosine counts as 0.
- `genres+embeddings`, `tags+embeddings`: `(1 - share) * Jaccard + share * cosine`.
- `embeddings-tags`: vectors of a text that also has the tags.
- In the whole catalog the content takes the place of the genres in the [formula of similarity](#similarity).
- Equal films are ordered by chance, for every user and every film in another way. The numbers of MovieLens grow with time, so an order by number would be a hint.

### Choice of parameters for new films

All choices were made on the validation part with **other** new films, those of the next value of the hash. [`results/tuning-cold.tsv`](results/tuning-cold.tsv) has every try. The test was run once, after the choice; the result is [`results/cold.json`](results/cold.json).

| Parameter | Tried | Chosen |
| --- | --- | --- |
| Model | e5 and MiniLM, float32 and int8 | e5 float32 |
| Neighbours | 1, 3, 5, 10, 30, 100, 300, 1000 | 3, for `tags+embeddings` 1 |
| Share of the vectors | 0.1, 0.3, 0.5, 0.7, 0.9 | with genres 0.9, with tags 0.1 |
| Weight next to common viewers | 0.02, 0.05, 0.1, 0.2, 0.4, 0.6 | genres 0.05; words and vectors 0.1; tags 0.4 |

Both shares are at the edge of the grid, so a blend tries to become its better part alone. After the first run of the grid three things were changed, still on the validation part: fewer than 10 neighbours were added, `genres+words` was added, and equal neighbours got an own order for every film, which made `genres` better.

### Limits of this comparison

- **Tags are too good here.** Authors of videos write tags before anyone has seen the video, and some write none. How much of the advantage is left on the platform is not known.
- MovieLens has titles of films, mostly English and often known to the model from its training. Titles of videos in Ukrainian are longer and less famous, and descriptions are not in this data at all. The [demo videos](../embeddings/README.md#demo-videos-by-eye) are only a look by eye.
- The new films are a random part of the catalog, not the newest ones. So a "new" film can be old and famous.
- The interval shows the chance in the choice of users, not of the new films. There is one set of them: on the validation part, with other films, `genres` has 0.0168 and `embeddings` 0.0497.

## How to repeat

Linux with Go, 250 MB of disk and 4 GB of free memory. From the root of the repository:

```bash
experiments/recommendations/scripts/fetch.sh      # downloads and checks ml-32m.zip
experiments/recommendations/scripts/test.sh       # all methods, both splits: about an hour, almost all of it is ALS
git diff --exit-code experiments/recommendations/results       # nothing changed
experiments/recommendations/scripts/tune.sh       # the choice of parameters, about 7 minutes and 5 GB of memory
experiments/recommendations/scripts/tune-als.sh   # the same for ALS, about 2 hours and 4 GB of memory

experiments/embeddings/scripts/vectors.sh         # films without likes: the vectors, about 20 minutes, needs Docker
experiments/recommendations/scripts/cold.sh tune  # the choice of parameters, 23 minutes
experiments/recommendations/scripts/cold.sh test  # the test, 40 minutes (most of it is ALS) and 5 GB of memory
```

`test.sh popular item-based` measures only the named methods. For one run:

```bash
cd backend
go run ./cmd/receval -data ../experiments/recommendations/data/ml-32m.zip -method item-based -baseline popular-recent -split date
```

The archive is read without unpacking. The result does not depend on `-threads`: runs of `item-based` with 1, 4 and 8 threads and of `item-based-content` with 4 and 8 gave the same files. ALS was compared on the full data with 3 and 5 threads after one step with 256 factors, because all steps do the same. Another processor architecture can round differently and change the last digits. For development use `fetch.sh ml-latest-small`.

## Limits

- **The boundary is different for every user** in the main split, so the training part has events of other people that are later than the test of this user, which a real site could not know. `popular-recent` is affected least, because it looks only at the days before the request. The [split by date](#one-date-for-all-users) has no such events, but only 7543 users, and their test can be years after the training.
- **MovieLens has ratings of films, not views of videos.** The result compares methods with each other and does not predict the quality on the platform.
- A film without a rating is not proof of dislike, so a good recommendation can count as a miss. Users with fewer than 10 test items cannot get a precision of 1 even from a perfect method.
- All users of the set rated at least 20 films. The result says nothing about guests and new users.
- The time is the moment of the rating, not of watching, and people often rate many films in one session.
- The order of equal times is a choice. Ordering them by film number instead changes no metric in the table by more than 0.0005.
- The interval shows only the chance in the choice of users, not the choice of the data set, the boundary or the threshold of 4.
