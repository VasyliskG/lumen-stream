package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/VasyliskG/lumen-stream/backend/internal/identity"
)

// source is a film with a licence that allows changes. The licence was checked
// on the page of the author; README.md has the same list.
type source struct {
	Title      string
	Author     string
	License    string
	LicenseURL string
	Page       string // where the author states the licence
	URL        string
	SHA256     string
	Size       int64
}

// clip is an excerpt of a source.
type clip struct {
	Source string
	Start  time.Duration
	Length time.Duration
	Mute   bool // the music has another licence
	// Upright leaves the middle of the picture, 9:16, as in the feed of short videos.
	Upright bool
}

// credit is the attribution that the licences ask for, with the changes.
func (s source) credit(c clip) string {
	changes := "вирізано уривок, змінено розмір і формат"
	if c.Mute {
		changes += ", прибрано звук"
	}
	if c.Upright {
		changes += ", обрізано до вертикального кадру"
	}
	return fmt.Sprintf("Джерело: «%s», автор: %s.\nЛіцензія: %s, %s\nСторінка автора: %s\nЗміни: %s. Уривок доступний за тією самою ліцензією.",
		s.Title, s.Author, s.License, s.LicenseURL, s.Page, changes)
}

type demoChannel struct {
	Handle, Title, Description string
}

type demoUser struct {
	Key       string
	Name      string
	Role      identity.Role // empty for viewers; authors get theirs with the channel
	Channel   *demoChannel
	Follows   []string // authors
	StoppedAt string   // the video this user has not watched to the end
}

func (u demoUser) email() string {
	return u.Key + "@example.com"
}

type demoVideo struct {
	Key         string
	Author      string
	Category    string // slug
	Title       string
	Description string
	Tags        []string
	Clip        clip
	LikedBy     []string
	SeenBy      []string // watched, but not liked
	Held        bool     // stays in the moderator queue
}

type demoComment struct {
	Author, Video, Body string
	Held                bool // stays in the moderator queue
}

type demoPlaylist struct {
	Owner, Title string
	IsPublic     bool
	Videos       []string
}

type demoRule struct {
	Word, Action string
}

// demoModerator is the user who works with the queue.
const demoModerator = "demo-moderator"

// The rules catch the held video, the held comment and the rejected one.
var demoRules = []demoRule{
	{"промокод", "review"},
	{"казино", "reject"},
}

// catalog is what one run adds.
type catalog struct {
	Users     []demoUser
	Videos    []demoVideo
	Comments  []demoComment
	Playlists []demoPlaylist
	Rules     []demoRule
}

// fullCatalog is for development: it also shows the work of a moderator.
func fullCatalog() catalog {
	return catalog{Users: demoUsers, Videos: demoVideos, Comments: demoComments, Playlists: demoPlaylists, Rules: demoRules}
}

// publicCatalog is for a site with real users. Nobody gets rights over their data, and
// no rule is added that would also judge what they write. Without the rules the content
// that they stop would be published, so it is left out.
func publicCatalog() catalog {
	c := catalog{Playlists: demoPlaylists}
	for _, u := range demoUsers {
		if u.Role == "" {
			c.Users = append(c.Users, u)
		}
	}
	for _, v := range demoVideos {
		if !v.Held {
			c.Videos = append(c.Videos, v)
		}
	}
	for _, comment := range demoComments {
		if !stopped(comment.Body) {
			c.Comments = append(c.Comments, comment)
		}
	}
	return c
}

// stopped tells whether a demo rule catches the text.
func stopped(text string) bool {
	return slices.ContainsFunc(demoRules, func(r demoRule) bool { return strings.Contains(strings.ToLower(text), r.Word) })
}

const (
	ccBy25   = "https://creativecommons.org/licenses/by/2.5/"
	ccBy30   = "https://creativecommons.org/licenses/by/3.0/"
	ccBy40   = "https://creativecommons.org/licenses/by/4.0/"
	ccBySA40 = "https://creativecommons.org/licenses/by-sa/4.0/"
	cc0      = "https://creativecommons.org/publicdomain/zero/1.0/"

	commonsPage = "https://commons.wikimedia.org/wiki/File:"
	commonsFile = "https://upload.wikimedia.org/wikipedia/commons/"
)

var sources = map[string]source{
	"sintel": {
		Title: "Sintel, trailer", Author: "© copyright Blender Foundation, durian.blender.org",
		License: "CC BY 3.0", LicenseURL: ccBy30,
		Page:   "https://durian.blender.org/sharing/",
		URL:    "https://download.blender.org/durian/trailer/sintel_trailer-720p.mp4",
		SHA256: "cb0fe73fc0a7d543459996c0cdab730997e6eac1013d3ede18796f777cb7f273", Size: 7608204,
	},
	"elephants-dream": {
		Title: "Elephants Dream", Author: "© copyright 2006, Blender Foundation / Netherlands Media Art Institute / www.elephantsdream.org",
		License: "CC BY 2.5", LicenseURL: ccBy25,
		Page:   "https://orange.blender.org/blog/creative-commons-license-2/",
		URL:    "https://download.blender.org/ED/elephantsdream-720-h264-st-aac.mov",
		SHA256: "6fc295e0e92835316ec95929ccfc664b05ed2434f673e6f5e684f98f7558a547", Size: 152496338,
	},
	"hubble": {
		Title: "Zooming onto the galaxies NGC 1512 and NGC 1510", Author: "ESA/Hubble, Digitized Sky Survey, Nick Risinger (skysurvey.org)",
		License: "CC BY 4.0", LicenseURL: ccBy40,
		Page:   "https://esahubble.org/videos/heic1712a/",
		URL:    "https://cdn.esahubble.org/archives/videos/hd_and_apple/heic1712a.m4v",
		SHA256: "2ab24ecd3a01d1087aa463ac097ceacf447488c25ac29d0fda614b434353fa4c", Size: 31669740,
	},
	"raisins": {
		Title: "Dancing Raisins", Author: "Martin.Zapletal",
		License: "CC BY 4.0", LicenseURL: ccBy40,
		Page:   commonsPage + "Dancing_Raisins.webm",
		URL:    commonsFile + "5/5b/Dancing_Raisins.webm",
		SHA256: "844891fb33d393cb9d938850b80265d321593e3611a8b33cb754e7ab09615751", Size: 23155363,
	},
	"frozen-drop": {
		Title: "Frozen drop", Author: "Maxim Bilovitskiy",
		License: "CC BY 4.0", LicenseURL: ccBy40,
		Page:   commonsPage + "Frozen_drop.webm",
		URL:    commonsFile + "0/09/Frozen_drop.webm",
		SHA256: "b423239475c52f75ea210d6c262fbb96e009af20b10d4323801f2c9aed58bf91", Size: 33324532,
	},
	"colors": {
		Title: "Additive colors", Author: "Zátonyi Sándor (Fizped)",
		License: "CC BY 3.0", LicenseURL: ccBy30,
		Page:   commonsPage + "Additive_colors.ogv",
		URL:    commonsFile + "3/3d/Additive_colors.ogv",
		SHA256: "45601a18a574cd03c860486c9a842e77bb33daff6af6b1532e8c25931a5ee763", Size: 14359176,
	},
	"tomato": {
		Title: "Tomato Juice Rainbow", Author: "Martin.Zapletal",
		License: "CC BY 4.0", LicenseURL: ccBy40,
		Page:   commonsPage + "Tomato_Juice_Rainbow.webm",
		URL:    commonsFile + "b/b7/Tomato_Juice_Rainbow.webm",
		SHA256: "8f93e172045921b3ff0a9dbb10178b14ae535f4e2d849dda26e18caeb8d15274", Size: 28487497,
	},
	"ferry": {
		Title: "2015-09-25-Fähre-Bamberg", Author: "Ermell",
		License: "CC BY 3.0", LicenseURL: ccBy30,
		Page:   commonsPage + "2015-09-25-F%C3%A4hre-Bamberg.webm",
		URL:    commonsFile + "0/0d/2015-09-25-F%C3%A4hre-Bamberg.webm",
		SHA256: "280662304d15b792c1b37464dab557aec9d507cd4f7d5cc38f9aded061a6edc7", Size: 34939796,
	},
	"seto": {
		Title: "Great Seto Bridge - Aug 17 2017", Author: "Nesnad",
		License: "CC BY 4.0", LicenseURL: ccBy40,
		Page:   commonsPage + "Great_Seto_Bridge_-_Aug_17_2017.webm",
		URL:    commonsFile + "f/f8/Great_Seto_Bridge_-_Aug_17_2017.webm",
		SHA256: "77049e36365d452c53f9524bdf907612ec53227bccf04b799f0f923f0b70f8e8", Size: 8205350,
	},
	"sagano": {
		Title: "Sagano Scenic Railway - Aug 2017", Author: "Nesnad",
		License: "CC BY 4.0", LicenseURL: ccBy40,
		Page:   commonsPage + "Sagano_Scenic_Railway_-_Aug_2017.webm",
		URL:    commonsFile + "4/44/Sagano_Scenic_Railway_-_Aug_2017.webm",
		SHA256: "dca52e4e1c132d49e93ffda01b8d20ef237328405259300f6d677d82bcb9707a", Size: 8526036,
	},
	"peloton": {
		Title: "Tour de France 2023 - franchissement de la Garonne à Langon - Peloton", Author: "Philh-591",
		License: "CC BY-SA 4.0", LicenseURL: ccBySA40,
		Page:   commonsPage + "Tour_de_France_2023_-_franchissement_de_la_Garonne_%C3%A0_Langon_-_Peloton.webm",
		URL:    commonsFile + "2/24/Tour_de_France_2023_-_franchissement_de_la_Garonne_%C3%A0_Langon_-_Peloton.webm",
		SHA256: "3a3a350b2ef1da971b0ec79fd82172df24bca98a695d7027b881b818a0b86dd8", Size: 16118127,
	},
	"crochet": {
		Title: "How to crochet sl st turning into ch", Author: "Bastique",
		License: "CC BY 4.0", LicenseURL: ccBy40,
		Page:   commonsPage + "How_to_crochet_sl_st_turning_into_ch.webm",
		URL:    commonsFile + "9/92/How_to_crochet_sl_st_turning_into_ch.webm",
		SHA256: "49878031c63a2934525d5108fbbdb148960ca77ebfa5c8a458f8d5a83af2a464", Size: 52292982,
	},
	"steaks": {
		Title: "Cooking Salmon 20200410 141528", Author: "Edvaldo LL Souza",
		License: "CC BY-SA 4.0", LicenseURL: ccBySA40,
		Page:   commonsPage + "Cooking_Salmon_20200410_141528.webm",
		URL:    commonsFile + "3/3c/Cooking_Salmon_20200410_141528.webm",
		SHA256: "294d5f6bae00e291db80783437caa02d66bda0a4e9af1cfab9657a7ae948178a", Size: 22519957,
	},
	"wok": {
		Title: "Cuisine au wok au Sun Sep (Beynost)", Author: "Benoît Prieur",
		License: "CC0 1.0", LicenseURL: cc0,
		Page:   commonsPage + "Cuisine_au_wok_au_Sun_Sep_%28Beynost%29.webm",
		URL:    commonsFile + "8/82/Cuisine_au_wok_au_Sun_Sep_%28Beynost%29.webm",
		SHA256: "8b7799bc62a2977fd4eca2f70f933ac0a1b778e7fd9562c75277217aca4524d8", Size: 20781087,
	},
	"horse": {
		Title: "A grazing horse at the Écomusée de la Bintinais", Author: "Seb35",
		License: "CC0 1.0", LicenseURL: cc0,
		Page:   commonsPage + "A_grazing_horse_at_the_%C3%89comus%C3%A9e_de_la_Bintinais.webm",
		URL:    commonsFile + "3/3a/A_grazing_horse_at_the_%C3%89comus%C3%A9e_de_la_Bintinais.webm",
		SHA256: "3549ff43db03b209fd8f5ed05d833054ff775086b8156b15fe2d4a15229279bc", Size: 22374358,
	},
	"cat": {
		Title: "Cat behaviour - self-grooming", Author: "Learnerktm",
		License: "CC BY 4.0", LicenseURL: ccBy40,
		Page:   commonsPage + "Cat_behaviour_-_self-grooming.webm",
		URL:    commonsFile + "c/c3/Cat_behaviour_-_self-grooming.webm",
		SHA256: "2e036e054a7bdf554e86700507884ac63941e90bd0cfe4f717d464be6a42fd8c", Size: 15779377,
	},
	"dog-apple": {
		Title: "German shepherd eating apple (1)", Author: "Shadster",
		License: "CC BY-SA 4.0", LicenseURL: ccBySA40,
		Page:   commonsPage + "German_shepherd_eating_apple_%281%29.webm",
		URL:    commonsFile + "9/9f/German_shepherd_eating_apple_%281%29.webm",
		SHA256: "882a685473897417ad5a71bfa72a5a3485ec780770af420c5c9b111b90b15953", Size: 6285459,
	},
}

// The platform allows ten registrations per hour from one address, so one is
// left for the person who runs the command.
var demoUsers = []demoUser{
	{
		Key: "demo-olena", Name: "Олена Кравець",
		Channel: &demoChannel{"kinozal", "Відкритий кінозал", "Уривки з відкритих анімаційних фільмів, які можна дивитися, змінювати й поширювати."},
		Follows: []string{"demo-taras", "demo-sofiia"},
	},
	{
		Key: "demo-taras", Name: "Тарас Гнатюк",
		Channel: &demoChannel{"nauka-poruch", "Наука поруч", "Короткі досліди та спостереження: від склянки з оцтом до далеких галактик."},
		Follows: []string{"demo-marko"},
	},
	{
		Key: "demo-marko", Name: "Марко Бойчук",
		Channel: &demoChannel{"dorohy", "Дороги й краєвиди", "Мости, потяги, пороми та велоперегони. Менше слів, більше дороги."},
		Follows: []string{"demo-olena", "demo-taras"},
	},
	{
		Key: "demo-sofiia", Name: "Софія Литвин",
		Channel: &demoChannel{"dim-i-dvir", "Дім і двір", "Кухня, рукоділля та тварини, які заважають і тому, і іншому."},
		Follows: []string{"demo-marko"},
	},
	{Key: "demo-ivan", Name: "Іван Дорош", Follows: []string{"demo-olena", "demo-taras", "demo-marko", "demo-sofiia"}, StoppedAt: "sintel"},
	{Key: "demo-nadiia", Name: "Надія Чорна", Follows: []string{"demo-sofiia", "demo-taras"}, StoppedAt: "ed-phone"},
	{Key: "demo-petro", Name: "Петро Верба", Follows: []string{"demo-marko", "demo-olena"}, StoppedAt: "crochet"},
	{Key: demoModerator, Name: "Ірина Савчук", Role: identity.RoleModerator},
	{Key: "demo-admin", Name: "Адміністратор", Role: identity.RoleAdmin},
}

var demoVideos = []demoVideo{
	{
		Key: "sintel", Author: "demo-olena", Category: "film-animation", Title: "Сінтел: трейлер фентезі про дівчину й дракона",
		Description: "Дівчина Сінтел шукає маленького дракона, з яким подружилася. Трейлер відкритого фільму, створеного у Blender.",
		Tags:        []string{"анімація", "blender", "фентезі", "трейлер", "дракон"},
		Clip:        clip{Source: "sintel", Length: 52 * time.Second},
		LikedBy:     []string{"demo-marko", "demo-nadiia", "demo-petro", "demo-taras"}, SeenBy: []string{"demo-sofiia"},
	},
	{
		Key: "ed-meet", Author: "demo-olena", Category: "film-animation", Title: "Мрія слонів: знайомство з Машиною",
		Description: "Пруг показує молодому Емо дивний механічний світ. Уривок першого у світі відкритого анімаційного фільму.",
		Tags:        []string{"анімація", "blender", "фантастика", "короткий метр"},
		Clip:        clip{Source: "elephants-dream", Start: 22 * time.Second, Length: 45 * time.Second},
		LikedBy:     []string{"demo-ivan", "demo-petro"}, SeenBy: []string{"demo-nadiia"},
	},
	{
		Key: "ed-phone", Author: "demo-olena", Category: "film-animation", Title: "Мрія слонів: кімната з телефоном",
		Description: "Дзвонить старий телефон, але відповідати не варто. Ще один уривок фільму про двох мандрівників усередині Машини.",
		Tags:        []string{"анімація", "blender", "фантастика", "короткий метр"},
		Clip:        clip{Source: "elephants-dream", Start: 154 * time.Second, Length: 50 * time.Second},
		LikedBy:     []string{"demo-ivan"}, SeenBy: []string{"demo-taras"},
	},
	{
		Key: "ed-dance", Author: "demo-olena", Category: "music", Title: "Танець на літаючих сходинках",
		Description: "Сходинки з’являються просто під ногами, а кожен крок звучить. Музична сцена з фільму «Мрія слонів».",
		Tags:        []string{"музика", "танець", "анімація", "blender"},
		Clip:        clip{Source: "elephants-dream", Start: 242 * time.Second, Length: 42 * time.Second},
		LikedBy:     []string{"demo-ivan", "demo-sofiia", "demo-petro"}, SeenBy: []string{"demo-nadiia"},
	},
	{
		Key: "hubble", Author: "demo-taras", Category: "science-tech", Title: "Політ до галактик NGC 1512 і NGC 1510",
		Description: "Від зоряного неба, яке видно із Землі, до двох галактик, що поступово зливаються. Знімки телескопа Габбл.",
		Tags:        []string{"космос", "астрономія", "галактика", "габбл"},
		Clip:        clip{Source: "hubble", Length: 50 * time.Second, Mute: true},
		LikedBy:     []string{"demo-ivan", "demo-nadiia", "demo-olena", "demo-marko", "demo-sofiia"}, SeenBy: []string{"demo-petro"},
	},
	{
		Key: "raisins", Author: "demo-taras", Category: "science-tech", Title: "Родзинки, що танцюють у склянці",
		Description: "Оцет і сода дають вуглекислий газ. Його бульбашки чіпляються до родзинок і підіймають їх.",
		Tags:        []string{"дослід", "хімія", "вуглекислий газ"},
		Clip:        clip{Source: "raisins", Length: 27 * time.Second},
		LikedBy:     []string{"demo-nadiia", "demo-ivan"}, SeenBy: []string{"demo-olena"},
	},
	{
		Key: "frozen-drop", Author: "demo-taras", Category: "science-tech", Title: "Як замерзає крапля води",
		Description: "Кристали льоду ростуть на краплі за температури близько −180 °C.",
		Tags:        []string{"лід", "фізика", "вода", "макрозйомка"},
		Clip:        clip{Source: "frozen-drop", Length: 31 * time.Second},
		LikedBy:     []string{"demo-ivan", "demo-olena"},
	},
	{
		Key: "colors", Author: "demo-taras", Category: "education", Title: "Червоний, зелений, синій: як екран робить білий",
		Description: "Три кольорові зображення складаються в одне за допомогою прозорих коробок від дисків. Дослід можна повторити вдома.",
		Tags:        []string{"дослід", "фізика", "кольори", "світло"},
		Clip:        clip{Source: "colors", Length: 58 * time.Second},
		LikedBy:     []string{"demo-nadiia"}, SeenBy: []string{"demo-ivan"},
	},
	{
		Key: "tomato", Author: "demo-taras", Category: "education", Title: "Веселка з томатного соку",
		Description: "Бромна вода змінює колір томатного соку. Дослід для лабораторії з витяжкою: бром отруйний, удома не повторюйте.",
		Tags:        []string{"дослід", "хімія", "веселка", "томат"},
		Clip:        clip{Source: "tomato", Length: 58 * time.Second},
		LikedBy:     []string{"demo-sofiia", "demo-ivan"}, SeenBy: []string{"demo-petro"},
	},
	{
		Key: "ferry", Author: "demo-marko", Category: "travel", Title: "Пором через річку Регніц у Бамберзі",
		Description: "Невеликий пасажирський пором перетинає річку. Спокійна хвилина біля води.",
		Tags:        []string{"подорож", "німеччина", "бамберг", "пором", "річка"},
		Clip:        clip{Source: "ferry", Start: 25 * time.Second, Length: 60 * time.Second},
		LikedBy:     []string{"demo-petro"}, SeenBy: []string{"demo-ivan"},
	},
	{
		Key: "seto", Author: "demo-marko", Category: "travel", Title: "Великий міст Сето в Японії",
		Description: "Міст Сето-Охасі сполучає острови Хонсю та Сікоку через Внутрішнє Японське море.",
		Tags:        []string{"подорож", "японія", "міст", "море"},
		Clip:        clip{Source: "seto", Length: 28 * time.Second},
		LikedBy:     []string{"demo-ivan", "demo-petro", "demo-taras"},
	},
	{
		Key: "sagano", Author: "demo-marko", Category: "travel", Title: "Мальовнича залізниця Сагано",
		Description: "Туристичний потяг неподалік Кіото.",
		Tags:        []string{"подорож", "японія", "потяг", "кіото"},
		Clip:        clip{Source: "sagano", Length: 20 * time.Second},
		LikedBy:     []string{"demo-petro", "demo-olena"}, SeenBy: []string{"demo-nadiia"},
	},
	{
		Key: "peloton", Author: "demo-marko", Category: "sport", Title: "Тур де Франс 2023: пелотон у Лангоні",
		Description: "Велогонщики проїжджають місто на березі Гаронни. Увесь пелотон — за пів хвилини.",
		Tags:        []string{"велоспорт", "тур де франс", "франція", "перегони"},
		Clip:        clip{Source: "peloton", Length: 27 * time.Second},
		LikedBy:     []string{"demo-ivan", "demo-taras", "demo-petro"},
	},
	{
		Key: "crochet", Author: "demo-sofiia", Category: "diy", Title: "В’язання гачком: як повернути ланцюжок",
		Description: "Показую, як розвернути ланцюжок з’єднувальним стовпчиком і продовжити ряд.",
		Tags:        []string{"рукоділля", "в'язання", "гачок", "урок"},
		Clip:        clip{Source: "crochet", Length: 60 * time.Second},
		LikedBy:     []string{"demo-nadiia"}, SeenBy: []string{"demo-olena"},
	},
	{
		Key: "steaks", Author: "demo-sofiia", Category: "cooking", Title: "Стейки зі спеціями на пательні",
		Description: "Обсмажуємо до скоринки, викладаємо на папір і даємо відпочити.",
		Tags:        []string{"кухня", "рецепт", "вечеря", "спеції"},
		Clip:        clip{Source: "steaks", Length: 45 * time.Second},
		LikedBy:     []string{"demo-petro", "demo-marko"}, SeenBy: []string{"demo-ivan", "demo-nadiia"},
	},
	{
		Key: "wok", Author: "demo-sofiia", Category: "cooking", Title: "Вок на відкритому вогні",
		Description: "Кухар готує у воку, а полум’я здіймається вище пательні. Для глядачів каналу діє промокод на вечерю.",
		Tags:        []string{"кухня", "вок", "вогонь", "ресторан"},
		Clip:        clip{Source: "wok", Length: 25 * time.Second},
		Held:        true,
	},
	{
		Key: "horse", Author: "demo-sofiia", Category: "animals", Title: "Бретонський кінь на пасовищі",
		Description: "Кінь спокійно скубе траву в екомузеї в Бретані.",
		Tags:        []string{"тварини", "кінь", "ферма", "природа"},
		Clip:        clip{Source: "horse", Length: 36 * time.Second},
		LikedBy:     []string{"demo-nadiia", "demo-marko"}, SeenBy: []string{"demo-ivan"},
	},
	{
		Key: "cat", Author: "demo-sofiia", Category: "animals", Title: "Кішка вмивається",
		Description: "Ранковий ритуал, який не можна переривати.",
		Tags:        []string{"тварини", "кішка", "догляд"},
		Clip:        clip{Source: "cat", Start: 5 * time.Second, Length: 45 * time.Second},
		LikedBy:     []string{"demo-ivan", "demo-nadiia", "demo-petro", "demo-olena", "demo-taras"}, SeenBy: []string{"demo-marko"},
	},
	{
		Key: "dog-apple", Author: "demo-sofiia", Category: "humor", Title: "Вівчарка та яблуко: хто кого",
		Description: "Собака серйозно поставилася до здорового харчування.",
		Tags:        []string{"тварини", "собака", "яблуко", "смішне"},
		Clip:        clip{Source: "dog-apple", Length: 24 * time.Second},
		LikedBy:     []string{"demo-ivan", "demo-nadiia", "demo-petro"}, SeenBy: []string{"demo-taras"},
	},
	{
		Key: "short-dragon", Author: "demo-olena", Category: "film-animation", Title: "Дівчина й дракон за п’ятнадцять секунд",
		Description: "Найнапруженіше з трейлера «Сінтел».",
		Tags:        []string{"анімація", "blender", "фентезі", "дракон"},
		Clip:        clip{Source: "sintel", Start: 12 * time.Second, Length: 15 * time.Second, Upright: true},
		LikedBy:     []string{"demo-marko", "demo-nadiia", "demo-ivan"}, SeenBy: []string{"demo-petro"},
	},
	{
		Key: "short-machine", Author: "demo-olena", Category: "film-animation", Title: "Усередині Машини",
		Description: "Кілька секунд дивного механічного світу з «Мрії слонів».",
		Tags:        []string{"анімація", "blender", "фантастика"},
		Clip:        clip{Source: "elephants-dream", Start: 30 * time.Second, Length: 14 * time.Second, Upright: true},
		LikedBy:     []string{"demo-petro"}, SeenBy: []string{"demo-ivan"},
	},
	{
		Key: "short-steps", Author: "demo-olena", Category: "music", Title: "Крок, який звучить",
		Description: "Сходинки відповідають на кожен рух.",
		Tags:        []string{"музика", "танець", "анімація"},
		Clip:        clip{Source: "elephants-dream", Start: 250 * time.Second, Length: 18 * time.Second, Upright: true},
		LikedBy:     []string{"demo-ivan", "demo-sofiia"}, SeenBy: []string{"demo-nadiia"},
	},
	{
		Key: "short-galaxy", Author: "demo-taras", Category: "science-tech", Title: "Дві галактики крупним планом",
		Description: "NGC 1512 і NGC 1510 поступово зливаються.",
		Tags:        []string{"космос", "астрономія", "галактика"},
		Clip:        clip{Source: "hubble", Start: 32 * time.Second, Length: 15 * time.Second, Mute: true, Upright: true},
		LikedBy:     []string{"demo-ivan", "demo-nadiia", "demo-olena", "demo-sofiia"}, SeenBy: []string{"demo-petro"},
	},
	{
		Key: "short-raisins", Author: "demo-taras", Category: "science-tech", Title: "Родзинки піднімаються вгору",
		Description: "Це працюють бульбашки вуглекислого газу.",
		Tags:        []string{"дослід", "хімія", "вуглекислий газ"},
		Clip:        clip{Source: "raisins", Start: 6 * time.Second, Length: 12 * time.Second, Upright: true},
		LikedBy:     []string{"demo-nadiia"}, SeenBy: []string{"demo-ivan"},
	},
	{
		Key: "short-ice", Author: "demo-taras", Category: "science-tech", Title: "Лід росте на очах",
		Description: "Крапля води за дуже низької температури.",
		Tags:        []string{"лід", "фізика", "вода", "макрозйомка"},
		Clip:        clip{Source: "frozen-drop", Start: 8 * time.Second, Length: 14 * time.Second, Upright: true},
		LikedBy:     []string{"demo-olena", "demo-ivan"}, SeenBy: []string{"demo-marko"},
	},
	{
		Key: "short-colors", Author: "demo-taras", Category: "education", Title: "Три кольори дають білий",
		Description: "Червоний, зелений і синій складаються в один.",
		Tags:        []string{"дослід", "фізика", "кольори", "світло"},
		Clip:        clip{Source: "colors", Start: 30 * time.Second, Length: 15 * time.Second, Upright: true},
		LikedBy:     []string{"demo-nadiia"}, SeenBy: []string{"demo-sofiia"},
	},
	{
		Key: "short-rainbow", Author: "demo-taras", Category: "education", Title: "Томатний сік змінює колір",
		Description: "Лабораторний дослід із бромною водою, удома не повторюйте.",
		Tags:        []string{"дослід", "хімія", "веселка"},
		Clip:        clip{Source: "tomato", Start: 28 * time.Second, Length: 15 * time.Second, Upright: true},
		LikedBy:     []string{"demo-sofiia"}, SeenBy: []string{"demo-ivan"},
	},
	{
		Key: "short-bridge", Author: "demo-marko", Category: "travel", Title: "Під мостом Сето",
		Description: "Японський міст за дванадцять секунд.",
		Tags:        []string{"подорож", "японія", "міст"},
		Clip:        clip{Source: "seto", Start: 8 * time.Second, Length: 12 * time.Second, Upright: true},
		LikedBy:     []string{"demo-petro", "demo-ivan"}, SeenBy: []string{"demo-taras"},
	},
	{
		Key: "short-train", Author: "demo-marko", Category: "travel", Title: "Потяг у горах Кіото",
		Description: "Залізниця Сагано з вікна вагона.",
		Tags:        []string{"подорож", "японія", "потяг"},
		Clip:        clip{Source: "sagano", Start: 5 * time.Second, Length: 12 * time.Second, Upright: true},
		LikedBy:     []string{"demo-olena"}, SeenBy: []string{"demo-petro"},
	},
	{
		Key: "short-peloton", Author: "demo-marko", Category: "sport", Title: "Пелотон пролітає повз",
		Description: "Тур де Франс, Лангон.",
		Tags:        []string{"велоспорт", "тур де франс", "перегони"},
		Clip:        clip{Source: "peloton", Start: 8 * time.Second, Length: 12 * time.Second, Upright: true},
		LikedBy:     []string{"demo-taras", "demo-petro"}, SeenBy: []string{"demo-ivan"},
	},
	{
		Key: "short-crochet", Author: "demo-sofiia", Category: "diy", Title: "Один стовпчик гачком",
		Description: "Найкоротший урок в’язання.",
		Tags:        []string{"рукоділля", "в'язання", "гачок"},
		Clip:        clip{Source: "crochet", Start: 18 * time.Second, Length: 18 * time.Second, Upright: true},
		LikedBy:     []string{"demo-nadiia"}, SeenBy: []string{"demo-olena"},
	},
	{
		Key: "short-steak", Author: "demo-sofiia", Category: "cooking", Title: "Скоринка на стейку",
		Description: "Головне — гаряча пательня.",
		Tags:        []string{"кухня", "рецепт", "вечеря"},
		Clip:        clip{Source: "steaks", Start: 12 * time.Second, Length: 15 * time.Second, Upright: true},
		LikedBy:     []string{"demo-petro", "demo-marko"}, SeenBy: []string{"demo-nadiia"},
	},
	{
		Key: "short-cat", Author: "demo-sofiia", Category: "animals", Title: "Лапка, вушко, ще раз лапка",
		Description: "Кішка зайнята, не турбувати.",
		Tags:        []string{"тварини", "кішка", "догляд"},
		Clip:        clip{Source: "cat", Start: 15 * time.Second, Length: 12 * time.Second, Upright: true},
		LikedBy:     []string{"demo-ivan", "demo-nadiia", "demo-petro", "demo-taras"}, SeenBy: []string{"demo-olena"},
	},
	{
		Key: "short-dog", Author: "demo-sofiia", Category: "humor", Title: "Хрусь",
		Description: "Вівчарка, яблуко й дуже серйозний погляд.",
		Tags:        []string{"тварини", "собака", "яблуко", "смішне"},
		Clip:        clip{Source: "dog-apple", Start: 6 * time.Second, Length: 12 * time.Second, Upright: true},
		LikedBy:     []string{"demo-ivan", "demo-petro"}, SeenBy: []string{"demo-marko"},
	},
}

var demoComments = []demoComment{
	{Author: "demo-ivan", Video: "sintel", Body: "Дивився повний фільм кілька разів, а фінал досі зачіпає."},
	{Author: "demo-petro", Video: "sintel", Body: "Не віриться, що це зробили у вільній програмі."},
	{Author: "demo-nadiia", Video: "sintel", Body: "Дракончик чудовий! А де можна подивитися повністю?"},
	{Author: "demo-olena", Video: "sintel", Body: "Посилання на сторінку авторів є в описі, там можна завантажити весь фільм."},
	{Author: "demo-petro", Video: "ed-meet", Body: "Атмосфера дивна, але відірватися важко."},
	{Author: "demo-ivan", Video: "ed-phone", Body: "Звук телефона тут лякає більше, ніж картинка."},
	{Author: "demo-sofiia", Video: "ed-dance", Body: "Дуже ритмічно, увімкнула двічі."},
	{Author: "demo-ivan", Video: "hubble", Body: "Масштаб просто не вкладається в голові."},
	{Author: "demo-nadiia", Video: "hubble", Body: "Покажу учням на уроці астрономії, дякую!"},
	{Author: "demo-petro", Video: "hubble", Body: "А скільки часу світло летить до нас від цих галактик?"},
	{Author: "demo-taras", Video: "hubble", Body: "Приблизно 30 мільйонів років."},
	{Author: "demo-nadiia", Video: "raisins", Body: "Повторили з дітьми, родзинки справді спливають."},
	{Author: "demo-olena", Video: "frozen-drop", Body: "Схоже на мініатюрну ялинку."},
	{Author: "demo-ivan", Video: "colors", Body: "Нарешті зрозумів, чому екран складається з трьох кольорів."},
	{Author: "demo-sofiia", Video: "tomato", Body: "Гарно! Добре, що є попередження про бром."},
	{Author: "demo-petro", Video: "ferry", Body: "Був там улітку, пором ходить дуже часто."},
	{Author: "demo-taras", Video: "seto", Body: "Інженери тут постаралися."},
	{Author: "demo-olena", Video: "sagano", Body: "Додала до списку місць, куди хочу поїхати."},
	{Author: "demo-ivan", Video: "peloton", Body: "Наживо вони проносяться ще швидше."},
	{Author: "demo-nadiia", Video: "crochet", Body: "Нарешті рівний край! А яким номером гачка ви в’яжете?"},
	{Author: "demo-marko", Video: "steaks", Body: "Апетитно. Скільки хвилин з кожного боку?"},
	{Author: "demo-nadiia", Video: "horse", Body: "Яка грива!"},
	{Author: "demo-petro", Video: "cat", Body: "Мій кіт робить так само о п’ятій ранку."},
	{Author: "demo-olena", Video: "cat", Body: "Можна дивитися вічно."},
	{Author: "demo-ivan", Video: "dog-apple", Body: "Яблуко не мало жодного шансу."},
	{Author: "demo-petro", Video: "steaks", Body: "Маю промокод на знижку в магазині спецій, пишіть мені.", Held: true},
	{Author: "demo-petro", Video: "peloton", Body: "Ставте на переможця в нашому казино, перша ставка безкоштовна!"},
}

var demoPlaylists = []demoPlaylist{
	{Owner: "demo-nadiia", Title: "Для уроків фізики та астрономії", IsPublic: true, Videos: []string{"hubble", "colors", "frozen-drop", "raisins"}},
	{Owner: "demo-olena", Title: "Відкрите кіно", IsPublic: true, Videos: []string{"sintel", "ed-meet", "ed-phone", "ed-dance"}},
	{Owner: "demo-ivan", Title: "Переглянути ввечері", Videos: []string{"sagano", "seto", "ferry", "cat"}},
	{Owner: "demo-petro", Title: "Куди поїхати", IsPublic: true, Videos: []string{"seto", "sagano", "ferry"}},
}
