package moderation

import "cmp"

// The studio shows the reason of a rejection as it is, so these texts are in
// the language of the interface.

// reasonAllowed goes to the service, which asks for a reason of every decision.
// Moderators may publish without one.
const reasonAllowed = "Порушень не знайдено."

// noteReported tells moderators why content without findings waits for them.
const noteReported = "Попередню версію відхилено через скарги глядачів, тому нову теж має переглянути модератор."

// reasons are the explanations for one kind of content.
type reasons struct {
	// general is for a rejection when the service does not say which item is wrong.
	general string
	byLabel map[string]string
	// notChecked is what moderators see in their queue.
	notChecked string
}

var videoReasons = reasons{
	general: "Перевірка знайшла у відео порушення правил платформи.",
	byLabel: map[string]string{
		labelTitle:       "Назва порушує правила платформи. Змініть її, і відео перевірять ще раз.",
		labelDescription: "Опис порушує правила платформи. Змініть його, і відео перевірять ще раз.",
		labelTags:        "Теги порушують правила платформи. Змініть їх, і відео перевірять ще раз.",
		labelFrame:       "У відео є кадри, які порушують правила платформи.",
	},
	notChecked: "Автоматична перевірка не змогла обробити це відео.",
}

var commentReasons = reasons{
	general:    "Коментар порушує правила платформи. Змініть текст, і коментар перевірять ще раз.",
	notChecked: "Автоматична перевірка не змогла обробити цей коментар.",
}

var channelReasons = reasons{
	general: "Назва або опис каналу порушує правила платформи. Змініть їх, і канал перевірять ще раз.",
	byLabel: map[string]string{
		labelTitle:       "Назва каналу порушує правила платформи. Змініть її, і канал перевірять ще раз.",
		labelDescription: "Опис каналу порушує правила платформи. Змініть його, і канал перевірять ще раз.",
	},
	notChecked: "Автоматична перевірка не змогла обробити назву й опис каналу.",
}

var playlistReasons = reasons{
	general:    "Назва плейлиста порушує правила платформи. Змініть її, і плейлист перевірять ще раз.",
	notChecked: "Автоматична перевірка не змогла обробити назву плейлиста.",
}

// rejectReason explains a rejection to the author. The words of a moderator come
// first. Otherwise the most certain finding tells which part to change; its
// category and explanation are written for moderators and stay in the service.
func rejectReason(check Check, items []Item, texts reasons) string {
	if check.Decision != nil && check.Decision.Reason != "" {
		return check.Decision.Reason
	}
	reason, best := texts.general, -1.0
	for _, f := range check.Findings {
		if f.ItemPosition < 0 || f.ItemPosition >= len(items) || f.Confidence <= best {
			continue
		}
		reason, best = cmp.Or(texts.byLabel[items[f.ItemPosition].Label], texts.general), f.Confidence
	}
	return reason
}
