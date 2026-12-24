package moderation

// The studio shows the reason of a rejection as it is, so these texts are in
// the language of the interface.
const (
	reasonGeneral = "Перевірка знайшла у відео порушення правил платформи."
	// Moderators see this one in their queue.
	reasonNotChecked        = "Автоматична перевірка не змогла обробити це відео."
	reasonCommentNotChecked = "Автоматична перевірка не змогла обробити цей коментар."

	// The service asks for a reason of every decision, and moderators may publish
	// without one.
	reasonAllowed = "Порушень не знайдено."

	reasonComment = "Коментар порушує правила платформи. Змініть текст, і коментар перевірять ще раз."
)

var reasonsByLabel = map[string]string{
	labelTitle:       "Назва порушує правила платформи. Змініть її, і відео перевірять ще раз.",
	labelDescription: "Опис порушує правила платформи. Змініть його, і відео перевірять ще раз.",
	labelTags:        "Теги порушують правила платформи. Змініть їх, і відео перевірять ще раз.",
	labelFrame:       "У відео є кадри, які порушують правила платформи.",
	labelComment:     reasonComment,
}

// rejectReason explains a rejection to the author. The words of a moderator come
// first. Otherwise the most certain finding tells which part to change; its
// category and explanation are written for moderators and stay in the service.
func rejectReason(check Check, items []Item, general string) string {
	if check.Decision != nil && check.Decision.Reason != "" {
		return check.Decision.Reason
	}
	reason, best := general, -1.0
	for _, f := range check.Findings {
		if f.ItemPosition < 0 || f.ItemPosition >= len(items) || f.Confidence <= best {
			continue
		}
		reason, best = reasonsByLabel[items[f.ItemPosition].Label], f.Confidence
	}
	return reason
}
