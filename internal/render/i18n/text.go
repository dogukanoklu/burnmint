package i18n

import "burnmint/internal/persona"

// Noun holds the forms of a counted noun.
type Noun struct {
	One, Other string
}

// BadgeText describes a persona badge.
type BadgeText struct {
	Name        string
	Description string
}

// Text holds the labels of one language. Labels ending in "Format" contain one
// %s verb.
type Text struct {
	WrappedFormat string // %s is the year or range of years
	ReportTitle   string

	TokensBurned   string
	APICost        string
	CacheSaved     string
	CacheSurcharge string // shown instead of CacheSaved if caching cost more
	Output         string
	CacheWrite     string
	CacheRead      string
	CacheHit       string
	CacheMisses    string
	TopSession     string
	TopTurn        string
	TopModel       string
	TopTool        string
	PeakContext    string
	NoBadges       string
	EstimateNote   string
	PartialNote    string

	Turn     Noun
	Session  Noun
	Overview string

	GeneratedFormat string
	DailyTokens     string
	WeeklyTokens    string
	ShowTable       string
	Badges          string
	Sessions        string
	Filter          string
	Date            string
	Project         string
	Model           string
	Tokens          string
	Cost            string
	Context         string
	Details         string
	CostliestTurns  string
	NoCacheMisses   string

	// Headings and labels of the dashboard.
	Activity       string
	Largest        string
	ActiveDays     string
	CurrentStreak  string
	LongestStreak  string
	Last24h        string
	ProjectTrend   string
	HourlyActivity string
	Models         string
	Tools          string
	Projects       string
	Less           string
	More           string
	Metrics        string

	Day Noun

	BadgeTexts map[persona.Badge]BadgeText
	Cards      CardText
}

var locales = []*Locale{english, turkish, kurmanji, sorani}

// English is the default locale.
var English = english

var english = &Locale{
	Code:    "en",
	decimal: ".", group: ",",
	thousand: "k", million: "M", billion: "B",
	symbolFirst: true,
	months: [12]string{
		"January", "February", "March", "April", "May", "June",
		"July", "August", "September", "October", "November", "December",
	},
	weekdays: [7]string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"},
	Text: Text{
		WrappedFormat:   "%s WRAPPED",
		ReportTitle:     "Usage report",
		TokensBurned:    "tokens burned",
		APICost:         "API-equivalent cost",
		CacheSaved:      "saved by cache",
		CacheSurcharge:  "cache surcharge",
		Output:          "output",
		CacheWrite:      "cache write",
		CacheRead:       "cache read",
		CacheHit:        "cache hit rate",
		CacheMisses:     "cache misses",
		TopSession:      "costliest session",
		TopTurn:         "costliest turn",
		TopModel:        "top model",
		TopTool:         "top tool",
		PeakContext:     "peak context",
		NoBadges:        "No persona badges earned in this period.",
		EstimateNote:    "Estimated at API prices, not an actual bill.",
		PartialNote:     "~ marks costs that exclude models without a known price.",
		Turn:            Noun{"turn", "turns"},
		Session:         Noun{"session", "sessions"},
		Overview:        "Overview",
		GeneratedFormat: "Generated %s",
		DailyTokens:     "Tokens per day",
		WeeklyTokens:    "Tokens per week",
		ShowTable:       "Show as table",
		Badges:          "Persona badges",
		Sessions:        "Sessions",
		Filter:          "Filter by project or session",
		Date:            "date",
		Project:         "project",
		Model:           "model",
		Tokens:          "tokens",
		Cost:            "cost",
		Context:         "context",
		Details:         "Show details",
		CostliestTurns:  "Costliest turns",
		NoCacheMisses:   "No cache misses.",
		Activity:        "Activity",
		Largest:         "Top projects",
		ActiveDays:      "active days",
		CurrentStreak:   "current streak",
		LongestStreak:   "longest streak",
		Last24h:         "last 24 hours",
		ProjectTrend:    "Project activity",
		HourlyActivity:  "Hours of the day",
		Models:          "Models",
		Tools:           "Tools",
		Projects:        "Projects",
		Less:            "less",
		More:            "more",
		Metrics:         "Details",
		Day:             Noun{"day", "days"},
		Cards:           englishCards,
		BadgeTexts: map[persona.Badge]BadgeText{
			persona.CacheAlchemist:   {"Cache Alchemist", "At least 90% of context came from the cache."},
			persona.ContextHoarder:   {"Context Hoarder", "At least 25% of turns carried 200k+ tokens."},
			persona.MidnightCompiler: {"Midnight Compiler", "Busiest between midnight and 5 am."},
			persona.ToolMaestro:      {"Tool Maestro", "One tool made at least 35% of all calls."},
			persona.SprintBurner:     {"Sprint Burner", "One day took over 40% of the spend."},
		},
	},
}

var turkish = &Locale{
	Code:    "tr",
	decimal: ",", group: ".",
	thousand: " bin", million: "M", billion: " milyar",
	percentLeading: true,
	months: [12]string{
		"Ocak", "Şubat", "Mart", "Nisan", "Mayıs", "Haziran",
		"Temmuz", "Ağustos", "Eylül", "Ekim", "Kasım", "Aralık",
	},
	weekdays: [7]string{"Paz", "Pzt", "Sal", "Çar", "Per", "Cum", "Cmt"},
	Text: Text{
		WrappedFormat:   "%s ÖZETİ",
		ReportTitle:     "Kullanım raporu",
		TokensBurned:    "yakılan token",
		APICost:         "API karşılığı maliyet",
		CacheSaved:      "önbellek tasarrufu",
		CacheSurcharge:  "önbellek ek ücreti",
		Output:          "çıktı",
		CacheWrite:      "önbelleğe yazma",
		CacheRead:       "önbellekten okuma",
		CacheHit:        "önbellek isabeti",
		CacheMisses:     "önbellek kaçağı",
		TopSession:      "en pahalı oturum",
		TopTurn:         "en pahalı tur",
		TopModel:        "en çok kullanılan model",
		TopTool:         "en çok kullanılan araç",
		PeakContext:     "en yüksek bağlam",
		NoBadges:        "Bu dönemde rozet kazanılmadı.",
		EstimateNote:    "API fiyatlarıyla yapılan tahmindir, gerçek fatura değildir.",
		PartialNote:     "~ işareti, fiyatı bilinmeyen modellerin hariç tutulduğu maliyetleri gösterir.",
		Turn:            Noun{"tur", "tur"},
		Session:         Noun{"oturum", "oturum"},
		Overview:        "Genel bakış",
		GeneratedFormat: "Oluşturulma: %s",
		DailyTokens:     "Günlük token",
		WeeklyTokens:    "Haftalık token",
		ShowTable:       "Tablo olarak göster",
		Badges:          "Kişilik rozetleri",
		Sessions:        "Oturumlar",
		Filter:          "Proje veya oturuma göre filtrele",
		Date:            "tarih",
		Project:         "proje",
		Model:           "model",
		Tokens:          "token",
		Cost:            "maliyet",
		Context:         "bağlam",
		Details:         "Ayrıntıları göster",
		CostliestTurns:  "En pahalı turlar",
		NoCacheMisses:   "Önbellek kaçağı yok.",
		Activity:        "Etkinlik",
		Largest:         "Öne çıkan projeler",
		ActiveDays:      "etkin gün",
		CurrentStreak:   "güncel seri",
		LongestStreak:   "en uzun seri",
		Last24h:         "son 24 saat",
		ProjectTrend:    "Proje etkinliği",
		HourlyActivity:  "Günün saatleri",
		Models:          "Modeller",
		Tools:           "Araçlar",
		Projects:        "Projeler",
		Less:            "az",
		More:            "çok",
		Metrics:         "Ayrıntılar",
		Day:             Noun{"gün", "gün"},
		Cards:           turkishCards,
		BadgeTexts: map[persona.Badge]BadgeText{
			persona.CacheAlchemist:   {"Önbellek Simyacısı", "Bağlamın en az %90'ı önbellekten geldi."},
			persona.ContextHoarder:   {"Bağlam İstifçisi", "Turların en az %25'i 200 binden fazla token taşıdı."},
			persona.MidnightCompiler: {"Gece Derleyicisi", "En yoğun saatlerin gece yarısı ile 05.00 arası."},
			persona.ToolMaestro:      {"Araç Maestrosu", "Çağrıların en az %35'ini tek bir araç yaptı."},
			persona.SprintBurner:     {"Sprint Yakıcısı", "Harcamanın %40'ından fazlası tek bir günde yapıldı."},
		},
	},
}

var kurmanji = &Locale{
	Code:    "kmr",
	decimal: ",", group: ".",
	thousand: "k", million: "M", billion: "B",
	percentLeading: true,
	months: [12]string{
		"Rêbendan", "Reşemî", "Adar", "Avrêl", "Gulan", "Pûşper",
		"Tîrmeh", "Gelawêj", "Rezber", "Kewçêr", "Sermawez", "Berfanbar",
	},
	weekdays: [7]string{"Yek", "Duş", "Sêş", "Çar", "Pên", "În", "Şem"},
	Text: Text{
		WrappedFormat:   "KURTEYA %s",
		ReportTitle:     "Rapora bikaranînê",
		TokensBurned:    "tokenên şewitî",
		APICost:         "mesref li gorî API'yê",
		CacheSaved:      "teserûfa cache'ê",
		CacheSurcharge:  "mesrefa zêde ya cache'ê",
		Output:          "derketin",
		CacheWrite:      "nivîsîna cache'ê",
		CacheRead:       "xwendina cache'ê",
		CacheHit:        "rêjeya cache'ê",
		CacheMisses:     "windakirina cache'ê",
		TopSession:      "danişîna herî biha",
		TopTurn:         "gera herî biha",
		TopModel:        "modela sereke",
		TopTool:         "amûra sereke",
		PeakContext:     "konteksta herî mezin",
		NoBadges:        "Di vê demê de tu nîşan nehatin bidestxistin.",
		EstimateNote:    "Li gorî bihayên API'yê texmîn e, ne fatûreya rastîn e.",
		PartialNote:     "~ mesrefên ku modelên bê biha tê de nînin nîşan dide.",
		Turn:            Noun{"ger", "ger"},
		Session:         Noun{"danişîn", "danişîn"},
		Overview:        "Nêrîna giştî",
		GeneratedFormat: "Hat çêkirin: %s",
		DailyTokens:     "Tokenên rojane",
		WeeklyTokens:    "Tokenên heftane",
		ShowTable:       "Wek tablo nîşan bide",
		Badges:          "Nîşanên kesayetiyê",
		Sessions:        "Danişîn",
		Filter:          "Li gorî proje an danişînê parzûn bike",
		Date:            "dîrok",
		Project:         "proje",
		Model:           "model",
		Tokens:          "token",
		Cost:            "mesref",
		Context:         "kontekst",
		Details:         "Hûrguliyan nîşan bide",
		CostliestTurns:  "Gerên herî biha",
		NoCacheMisses:   "Windakirina cache'ê tune.",
		Activity:        "Çalakî",
		Largest:         "Projeyên sereke",
		ActiveDays:      "rojên çalak",
		CurrentStreak:   "rêza niha",
		LongestStreak:   "rêza herî dirêj",
		Last24h:         "24 saetên dawî",
		ProjectTrend:    "Çalakiya projeyan",
		HourlyActivity:  "Saetên rojê",
		Models:          "Model",
		Tools:           "Amûr",
		Projects:        "Proje",
		Less:            "kêm",
		More:            "zêde",
		Metrics:         "Hûrgulî",
		Day:             Noun{"roj", "roj"},
		Cards:           kurmanjiCards,
		BadgeTexts: map[persona.Badge]BadgeText{
			persona.CacheAlchemist:   {"Kîmyagerê Cache'ê", "Herî kêm %90 ji kontekstê ji cache'ê hat."},
			persona.ContextHoarder:   {"Embarkerê Kontekstê", "Herî kêm %25 ji geran ji 200k tokenan zêdetir bûn."},
			persona.MidnightCompiler: {"Berhevkarê Nîvê Şevê", "Herî zêde di navbera nîvê şevê û 05:00 de."},
			persona.ToolMaestro:      {"Maestroyê Amûran", "Amûrekê herî kêm %35 ji bangan kir."},
			persona.SprintBurner:     {"Şewitînerê Sprintê", "Ji %40 zêdetirê mesrefê di rojekê de çêbû."},
		},
	},
}

var sorani = &Locale{
	Code:    "ckb",
	RTL:     true,
	decimal: ".", group: ",",
	thousand: "k", million: "M", billion: "B",
	symbolFirst: true,
	months: [12]string{
		"کانوونی دووەم", "شوبات", "ئازار", "نیسان", "ئایار", "حوزەیران",
		"تەممووز", "ئاب", "ئەیلوول", "تشرینی یەکەم", "تشرینی دووەم", "کانوونی یەکەم",
	},
	weekdays: [7]string{"یەک", "دوو", "سێ", "چوار", "پێنج", "هەینی", "شەممە"},
	Text: Text{
		WrappedFormat:   "پوختەی %s",
		ReportTitle:     "ڕاپۆرتی بەکارهێنان",
		TokensBurned:    "تۆکنی سووتاو",
		APICost:         "تێچوو بەپێی نرخی API",
		CacheSaved:      "پاشەکەوتی کاش",
		CacheSurcharge:  "تێچووی زیادەی کاش",
		Output:          "دەرکراو",
		CacheWrite:      "نووسینی کاش",
		CacheRead:       "خوێندنەوەی کاش",
		CacheHit:        "ڕێژەی کاش",
		CacheMisses:     "لەدەستدانی کاش",
		TopSession:      "گرانترین دانیشتن",
		TopTurn:         "گرانترین گەڕ",
		TopModel:        "بەکارهێنراوترین مۆدێل",
		TopTool:         "بەکارهێنراوترین ئامراز",
		PeakContext:     "گەورەترین کۆنتێکست",
		NoBadges:        "لەم ماوەیەدا هیچ نیشانەیەک بەدەست نەهات.",
		EstimateNote:    "بەپێی نرخی API خەمڵێنراوە، پسووڵەی ڕاستەقینە نییە.",
		PartialNote:     "نیشانەی ~ واتە مۆدێلە بێ نرخەکان لە تێچووەکەدا نین.",
		Turn:            Noun{"گەڕ", "گەڕ"},
		Session:         Noun{"دانیشتن", "دانیشتن"},
		Overview:        "پوختەی گشتی",
		GeneratedFormat: "دروستکراوە: %s",
		DailyTokens:     "تۆکنی ڕۆژانە",
		WeeklyTokens:    "تۆکنی هەفتانە",
		ShowTable:       "وەک خشتە پیشانی بدە",
		Badges:          "نیشانەکانی کەسایەتی",
		Sessions:        "دانیشتنەکان",
		Filter:          "پاڵاوتن بەپێی پڕۆژە یان دانیشتن",
		Date:            "بەروار",
		Project:         "پڕۆژە",
		Model:           "مۆدێل",
		Tokens:          "تۆکن",
		Cost:            "تێچوو",
		Context:         "کۆنتێکست",
		Details:         "وردەکارییەکان پیشان بدە",
		CostliestTurns:  "گرانترین گەڕەکان",
		NoCacheMisses:   "هیچ لەدەستدانێکی کاش نییە.",
		Activity:        "چالاکی",
		Largest:         "پڕۆژە سەرەکییەکان",
		ActiveDays:      "ڕۆژی چالاک",
		CurrentStreak:   "زنجیرەی ئێستا",
		LongestStreak:   "درێژترین زنجیرە",
		Last24h:         "دوا 24 کاتژمێر",
		ProjectTrend:    "چالاکیی پڕۆژەکان",
		HourlyActivity:  "کاتژمێرەکانی ڕۆژ",
		Models:          "مۆدێلەکان",
		Tools:           "ئامرازەکان",
		Projects:        "پڕۆژەکان",
		Less:            "کەم",
		More:            "زۆر",
		Metrics:         "وردەکارییەکان",
		Day:             Noun{"ڕۆژ", "ڕۆژ"},
		Cards:           soraniCards,
		BadgeTexts: map[persona.Badge]BadgeText{
			persona.CacheAlchemist:   {"کیمیاگەری کاش", "لانیکەم \u206690%\u2069 لە کۆنتێکست لە کاشەوە هات."},
			persona.ContextHoarder:   {"کۆکەرەوەی کۆنتێکست", "لانیکەم \u206625%\u2069 لە گەڕەکان زیاتر لە \u2066200k\u2069 تۆکنیان هەبوو."},
			persona.MidnightCompiler: {"کۆمپایلەری نیوەشەو", "زۆرترین چالاکی لە نێوان نیوەشەو و \u206605:00\u2069."},
			persona.ToolMaestro:      {"مایسترۆی ئامرازەکان", "یەک ئامراز لانیکەم \u206635%\u2069 لە بانگکردنەکانی ئەنجام دا."},
			persona.SprintBurner:     {"سووتێنەری سپرینت", "زیاتر لە \u206640%\u2069 لە تێچوو لە یەک ڕۆژدا بوو."},
		},
	},
}
