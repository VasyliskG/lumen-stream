package moderation

// The studio shows the reason of a rejection as it is, so these texts are in
// the language of the interface.
const (
	reasonGeneral = "Перевірка знайшла у відео порушення правил платформи."
	// Moderators see this one in their queue.
	reasonNotChecked = "Автоматична перевірка не змогла обробити це відео."
)

var reasonsByLabel = map[string]string{
	labelTitle:       "Назва порушує правила платформи. Змініть її, і відео перевірять ще раз.",
	labelDescription: "Опис порушує правила платформи. Змініть його, і відео перевірять ще раз.",
	labelTags:        "Теги порушують правила платформи. Змініть їх, і відео перевірять ще раз.",
	labelFrame:       "У відео є кадри, які порушують правила платформи.",
}

// rejectReason explains a rejection to the author. The words of a moderator come
// first. Otherwise the most certain finding tells which part to change; its
// category and explanation are written for moderators and stay in the service.
func rejectReason(check Check, items []Item) string {
	if check.Decision != nil && check.Decision.Reason != "" {
		return check.Decision.Reason
	}
	reason, best := reasonGeneral, -1.0
	for _, f := range check.Findings {
		if f.ItemPosition < 0 || f.ItemPosition >= len(items) || f.Confidence <= best {
			continue
		}
		reason, best = reasonsByLabel[items[f.ItemPosition].Label], f.Confidence
	}
	return reason
}
