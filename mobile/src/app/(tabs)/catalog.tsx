import { useInfiniteQuery, useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { StyleSheet, View } from 'react-native';
import { catalogQuery, categoriesQuery } from '../../api/queries.ts';
import { useMessages } from '../../i18n/messages.ts';
import { Button } from '../../ui/Button.tsx';
import { Choice } from '../../ui/Choice.tsx';
import { Field } from '../../ui/Field.tsx';
import { PagedList } from '../../ui/PagedList.tsx';
import { Empty } from '../../ui/States.tsx';
import { space } from '../../ui/theme.ts';
import { useProgress } from '../../videos/useProgress.ts';
import { VideoItem } from '../../videos/VideoItem.tsx';

const allCategories = 0;
const maxQueryLength = 200; // the limit of the API

export default function CatalogScreen() {
  const t = useMessages();
  const [input, setInput] = useState('');
  const [q, setQuery] = useState('');
  const [categoryId, setCategory] = useState(allCategories);
  const { data: categories } = useQuery(categoriesQuery);
  const progress = useProgress();
  const list = useInfiniteQuery(
    catalogQuery({
      q: q || undefined,
      categoryId: categoryId || undefined,
      // The best matches come first in a search, the newest videos in other lists.
      sort: q ? 'relevance' : 'newest',
    }),
  );
  const search = () => setQuery(input.trim());

  // An element and not a component: a new component would take the focus from the field.
  const header = (
    <View style={styles.header}>
      <View style={styles.search}>
        <Field
          testID="search"
          label={t.catalog.searchLabel}
          value={input}
          onChangeText={setInput}
          onSubmitEditing={search}
          returnKeyType="search"
          inputMode="search"
          maxLength={maxQueryLength}
        />
        <Button label={t.catalog.searchButton} onPress={search} />
        {q !== '' && (
          <Button
            isQuiet
            label={t.mobile.clearSearch}
            onPress={() => {
              setInput('');
              setQuery('');
            }}
          />
        )}
      </View>
      {categories && (
        <Choice
          label={t.catalog.categories}
          value={categoryId}
          options={[
            { value: allCategories, label: t.catalog.allCategories },
            ...categories.map((category) => ({
              value: category.id,
              label: t.common.categoryName(category),
            })),
          ]}
          onChoose={setCategory}
        />
      )}
    </View>
  );

  return (
    <PagedList
      list={list}
      keyOf={({ id }) => id}
      renderItem={(video) => <VideoItem video={video} progress={progress.get(video.id)} />}
      loadingLabel={t.common.loadingVideos}
      empty={<Empty text={t.mobile.nothingFound} />}
      header={header}
    />
  );
}

const styles = StyleSheet.create({
  header: { gap: space.s },
  search: { gap: space.s, paddingHorizontal: space.m },
});
