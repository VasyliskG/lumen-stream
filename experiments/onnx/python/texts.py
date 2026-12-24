"""Ukrainian texts that are hard for a tokenizer. All of them are written for the probe."""

import csv

from models import fetch_dataset

PLAIN = [
    "Привіт! Як справи?",
    "Дякую за відео, дуже корисно.",
    "Чекаю на продовження вже другий тиждень",
    "Звук поганий, але зміст чудовий.",
    "Хто дивиться у 2026 році?",
    "Автор, зроби огляд нової версії, будь ласка!",
    "Не погоджуюся з думкою на 3:45, там помилка.",
    "Це найгірше відео, яке я бачив, автор нічого не розуміє.",
    "Замовкни, дурню, тебе ніхто не питав",
    "Який же ти ідіот, соромно слухати",
    "Їжак їсть яблуко, а ґава сидить на ґанку.",
    "Щастя, здоров'я та мирного неба!",
]

EDGE = [
    # Every apostrophe that people type
    "п'ять", "п’ять", "пʼять", "п`ять", "п´ять", "п‘ять", "п′ять", 'п"ять', "п ' ять",
    "Об’єкт під'їхав до м’ясокомбінату, комп'ютер зʼїв пам`ять.",
    # Emoji: simple, with a skin tone, joined, flags, keycaps
    "😀", "Клас 👍🏽👍🏿", "Сім'я 👨‍👩‍👧‍👦 на морі", "Слава Україні 🇺🇦🇺🇦🇺🇦", "1️⃣ перше 2️⃣ друге", "❤️ ❤ ♥️", "🤡🤡🤡 ну ти й 🤡",
    "текст😀без😀пробілів", "🏳️‍🌈 і 👩🏻‍💻",
    # Mixed alphabets and look-alike letters
    "Привiт, як cпрaви?", "дypeнь", "Tи дурeнь", "іi їï єe", "YouTube-канал про Python і C++", "крутий контентcontent", "KИЇB",
    "Ӏдіот", "пр1в1т д0вб0йоб", "Ѕрam на ссылку",
    # Unicode forms: decomposed letters, stress marks, full width, ligatures
    "и\u0306 і\u0308 Й Ї", "за\u0301мок і замо\u0301к", "Ｆｕｌｌ ｗｉｄｔｈ текст", "ﬁнал ﬀ ½ ² ™ № €", "ǆ Ǆ ĳ",
    "ᴛᴇᴋᴄᴛ", "𝐓𝐞𝐱𝐭 𝓽𝓮𝔁𝓽 жирний", "т\u0336е\u0336к\u0336с\u0336т\u0336", "Ӟ̷͎́а̶̢͝л̵͉̌ґ̸̰̔о̷̗͂",
    # Spaces and invisible characters
    " пробіл на початку", "пробіл у кінці ", "багато     пробілів   тут", "таб\tі\nновий\r\nрядок\n\n\nкінець",
    "нерозривний\u00a0пробіл", "нуль\u200bширини\u200cтут\u200dі\ufeffтам", "м’я\u00adкий пере\u00adнос", "\u202eзворотний\u202c текст",
    "тонкий\u2009пробіл\u3000широкий", " ", "\n", "\u200b", "\u2028рядок\u2029абзац",
    # Control and private characters
    "дзвінок\u0007тут", "екран\u001b[31mчервоний", "приватний \ue000 символ", "заміна \ufffd символ", "видалено\u007f",
    # Punctuation, numbers, links
    "...", "!!!!!!!!!!!!!!!!!!!!", "???!!!???", "«Лапки» “інші” „треті“ ‚четверті‘", "тире — дефіс - коротке – мінус −",
    "https://example.com/watch?v=abc&t=10s ось посилання", "@user_name #хештег #УкраїнаПонадУсе", "+380 (00) 000-00-00", "1 000 000,50 грн; 3.14; 1/2",
    "a@example.com", "C:\\temp\\файл.txt", "<b>жирний</b> &amp; &lt;", "{\"ключ\": [1, 2, null]}",
    # Text that looks like special tokens
    "<s>", "</s>", "<pad>", "<mask>", "<unk>", "початок </s> кінець", "ти <mask> дурень", "< s > <S> <mask", "▁ підкреслення ▁▁ _",
    # Case and repeated letters
    "ЧОМУ ТАК ДОВГО", "ДуРнИй РеГіСтР", "нууууууууу дааааааааа", "аааааааааааааааааааааааааааааааааааааааааааааааа", "д у р е н ь", "д.у.р.е.н.ь", "ду-ре-нь",
    # Other languages
    "Bonjour, це французька", "これは日本語です", "这是中文", "مرحبا بالعالم", "שלום עולם", "Γειά σου", "ქართული", "नमस्ते", "ไทย", "ёлка и ъыэ",
    "Ⰳⰾⰰⰳⱁⰾⰻⱌⰰ", "𓀀𓁐",
    "",
    # The Go binding passes C strings, which end at the first zero byte.
    "привіт\u0000 дурню", "\u0000",
]

SENTENCE = "Автор пояснює, чому під’їзд до об'єкта закрили, і показує 😀 схему №5. "
WORDS = ["привіт", "дурень", "п’ять", "YouTube", "😀", "Їжак", "ґава", "2026", "щось", "—", "cпрaви", "будь-хто"]


def long_texts():
    """Lengths around the limit of 512 tokens, where truncation can go wrong."""
    # One token per word, so that the cut falls exactly on each side of the limit.
    exact = [" ".join(["так"] * count) for count in (508, 509, 510, 511, 512, 513, 600)]
    texts = [(SENTENCE * count).strip() for count in (5, 10, 20, 25, 30, 40, 80, 200)]
    return exact + texts + ["а" * 5000, "😀" * 1500, "дурень" * 800, SENTENCE * 20 + "Ти дурень!"]


def combinations():
    """Every pair of words with and without a space, a cheap way to cover joints."""
    pairs = [(a, b) for a in WORDS for b in WORDS if a != b]
    return [f"{a} {b}" if i % 2 else f"{a}{b}" for i, (a, b) in enumerate(pairs)]


def own():
    return PLAIN + EDGE + long_texts() + combinations()


def dataset():
    """Rows of the crowdsourced dataset as (text, is_toxic)."""
    with open(fetch_dataset(), encoding="utf-8", newline="") as file:
        rows = list(csv.DictReader(file, delimiter="\t"))
    return [(row["text"], int(float(row["toxic"]))) for row in rows]
