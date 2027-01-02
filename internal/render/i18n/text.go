package i18n

import "github.com/dogukanoklu/burnmint/internal/persona"

// Noun holds the forms of a counted noun.
type Noun struct {
	One, Other string
}

// BadgeText describes a persona badge.
type BadgeText struct {
	Name        string
	Description string
}

// LimitText labels the usage limits of a live report.
type LimitText struct {
	Title        string
	ShowInHeader string
	Auto         string // the header shows the fullest limits

	FiveHours string // names of windows
	Daily     string
	Weekly    string

	HasReset       string // in place of a value from before a reset
	ResetsFormat   string // %s is a time
	ResetsInFormat string // %s is a duration
	PaceFormat     string // %s is a time
	AgoFormat      string // %s is a duration
	NotUpdated     string // the last request for the limits failed
	DaysFormat     string // %s is a number, as in the next two
	HoursFormat    string
	MinutesFormat  string

	LogsNote       string // what the shares of projects come from
	NoLocalUsage   string
	NotifyFormat   string // %s is a percentage
	On             string
	Off            string
	NoSystemAccess string // warnings stay inside the page
	Unavailable    string
	Loading        string
	Details        string
}

// Text holds the labels of one language. Labels ending in "Format" contain one
// %s verb.
type Text struct {
	MintmarkFormat string // %s is the year or range of years
	ReportTitle    string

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
	PeakContext    string
	NoBadges       string
	EstimateNote   string
	PartialNote    string

	Turn     Noun
	Session  Noun
	Overview string

	GeneratedFormat string
	UpdatedFormat   string // replaces GeneratedFormat in a live report
	Live            string // switch for live updates
	Disconnected    string
	DailyUsage      string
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
	CostliestTurns  string

	// Headings and labels of the dashboard.
	Activity       string
	ActiveDays     string
	CurrentStreak  string
	LongestStreak  string
	ProjectTrend   string
	HourlyActivity string
	Models         string
	Tools          string
	Projects       string
	Less           string
	More           string

	// Filters and analyses of the report.
	Source          string
	All             string
	AllProjects     string
	AllModels       string
	Period          string
	From            string
	To              string
	Reset           string
	PreviousMonth   string
	NextMonth       string
	NoMatches       string
	Comparison      string
	CostPerMillion  string
	Compactions     string
	CacheContext    string
	TokenMix        string
	Input           string
	CacheTrend      string
	ContextSizes    string
	LargestContexts string
	ContextHistory  string
	ShowMore        string
	BadgeScope      string
	CardScope       string
	NeedsScript     string

	Day Noun

	Limits LimitText

	BadgeTexts map[persona.Badge]BadgeText
	Cards      CardText `json:"-"`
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
		MintmarkFormat:  "%s MINTMARK",
		ReportTitle:     "Usage report",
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
		PeakContext:     "peak context",
		NoBadges:        "No persona badges earned in this period.",
		EstimateNote:    "Estimated at API prices, not an actual bill.",
		PartialNote:     "~ marks costs that exclude models without a known price.",
		Turn:            Noun{"turn", "turns"},
		Session:         Noun{"session", "sessions"},
		Overview:        "Overview",
		GeneratedFormat: "Generated %s",
		UpdatedFormat:   "Updated %s",
		Live:            "Live",
		Disconnected:    "Connection lost",
		DailyUsage:      "Usage per day",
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
		CostliestTurns:  "Costliest turns",
		Activity:        "Activity",
		ActiveDays:      "active days",
		CurrentStreak:   "current streak",
		LongestStreak:   "longest streak",
		ProjectTrend:    "Project activity",
		HourlyActivity:  "Hours of the day",
		Models:          "Models",
		Tools:           "Tools",
		Projects:        "Projects",
		Less:            "less",
		More:            "more",
		Source:          "source",
		All:             "All",
		AllProjects:     "All projects",
		AllModels:       "All models",
		Period:          "Period",
		From:            "From",
		To:              "To",
		Reset:           "Reset filters",
		PreviousMonth:   "Previous month",
		NextMonth:       "Next month",
		NoMatches:       "No usage matches these filters.",
		Comparison:      "Sources compared",
		CostPerMillion:  "cost per 1M tokens",
		Compactions:     "compactions",
		CacheContext:    "Cache and context",
		TokenMix:        "Token mix",
		Input:           "uncached input",
		CacheTrend:      "Cache hit rate over time",
		ContextSizes:    "Context per turn",
		LargestContexts: "Largest contexts",
		ContextHistory:  "Context during the session",
		ShowMore:        "Show more",
		BadgeScope:      "Badges cover the full period and change only with the source.",
		CardScope:       "The cards cover the whole report, whatever the filters.",
		NeedsScript:     "The charts, tables, and filters need JavaScript.",
		Day:             Noun{"day", "days"},
		Limits: LimitText{
			Title:          "Usage limits",
			ShowInHeader:   "Show in header",
			Auto:           "Auto",
			FiveHours:      "5h",
			Daily:          "Daily",
			Weekly:         "Weekly",
			HasReset:       "reset",
			ResetsFormat:   "Resets %s",
			ResetsInFormat: "Resets in %s",
			PaceFormat:     "At this pace full %s",
			AgoFormat:      "%s ago",
			DaysFormat:     "%sd",
			HoursFormat:    "%sh",
			MinutesFormat:  "%sm",
			LogsNote:       "From the logs of this computer",
			NoLocalUsage:   "Nothing used on this computer",
			NotifyFormat:   "Notify at %s",
			On:             "On",
			Off:            "Off",
			NoSystemAccess: "no system access",
			Unavailable:    "Could not be read",
			NotUpdated:     "Not updated",
			Loading:        "Reading limits…",
			Details:        "Details",
		},
		Cards: englishCards,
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
	thousand: " bin", million: " Mn", billion: " Mr",
	percentLeading: true,
	months: [12]string{
		"Ocak", "Şubat", "Mart", "Nisan", "Mayıs", "Haziran",
		"Temmuz", "Ağustos", "Eylül", "Ekim", "Kasım", "Aralık",
	},
	weekdays: [7]string{"Paz", "Pzt", "Sal", "Çar", "Per", "Cum", "Cmt"},
	Text: Text{
		MintmarkFormat:  "%s ÖZETİ",
		ReportTitle:     "Kullanım raporu",
		APICost:         "API karşılığı maliyet",
		CacheSaved:      "önbellek tasarrufu",
		CacheSurcharge:  "önbellek ek ücreti",
		Output:          "çıktı",
		CacheWrite:      "önbelleğe yazma",
		CacheRead:       "önbellekten okuma",
		CacheHit:        "önbellek isabeti",
		CacheMisses:     "önbellek ıskası",
		TopSession:      "en pahalı oturum",
		TopTurn:         "en pahalı tur",
		TopModel:        "en çok kullanılan model",
		PeakContext:     "en yüksek bağlam",
		NoBadges:        "Bu dönemde rozet kazanılmadı.",
		EstimateNote:    "API fiyatlarıyla yapılan tahmindir, gerçek fatura değildir.",
		PartialNote:     "~ işareti, fiyatı bilinmeyen modellerin hariç tutulduğu maliyetleri gösterir.",
		Turn:            Noun{"tur", "tur"},
		Session:         Noun{"oturum", "oturum"},
		Overview:        "Genel bakış",
		GeneratedFormat: "Oluşturulma: %s",
		UpdatedFormat:   "Güncellenme: %s",
		Live:            "Canlı",
		Disconnected:    "Bağlantı kesildi",
		DailyUsage:      "Günlük kullanım",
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
		CostliestTurns:  "En pahalı turlar",
		Activity:        "Etkinlik",
		ActiveDays:      "etkin gün",
		CurrentStreak:   "güncel seri",
		LongestStreak:   "en uzun seri",
		ProjectTrend:    "Proje etkinliği",
		HourlyActivity:  "Günün saatleri",
		Models:          "Modeller",
		Tools:           "Araçlar",
		Projects:        "Projeler",
		Less:            "az",
		More:            "çok",
		Source:          "kaynak",
		All:             "Tümü",
		AllProjects:     "Tüm projeler",
		AllModels:       "Tüm modeller",
		Period:          "Dönem",
		From:            "Başlangıç",
		To:              "Bitiş",
		Reset:           "Filtreleri sıfırla",
		PreviousMonth:   "Önceki ay",
		NextMonth:       "Sonraki ay",
		NoMatches:       "Bu filtrelerle eşleşen kullanım yok.",
		Comparison:      "Kaynak karşılaştırması",
		CostPerMillion:  "1 milyon token başına maliyet",
		Compactions:     "bağlam sıkıştırma",
		CacheContext:    "Önbellek ve bağlam",
		TokenMix:        "Token dağılımı",
		Input:           "önbelleksiz girdi",
		CacheTrend:      "Önbellek isabetinin seyri",
		ContextSizes:    "Tur başına bağlam",
		LargestContexts: "En büyük bağlamlar",
		ContextHistory:  "Oturum boyunca bağlam",
		ShowMore:        "Daha fazla göster",
		BadgeScope:      "Rozetler tüm dönemi kapsar, yalnızca seçilen kaynağa göre değişir.",
		CardScope:       "Kartlar filtrelerden bağımsız olarak raporun tamamını kapsar.",
		NeedsScript:     "Grafikler, tablolar ve filtreler için JavaScript gerekir.",
		Day:             Noun{"gün", "gün"},
		Limits: LimitText{
			Title:          "Kullanım limitleri",
			ShowInHeader:   "Başlıkta göster",
			Auto:           "Otomatik",
			FiveHours:      "5 sa",
			Daily:          "Günlük",
			Weekly:         "Haftalık",
			HasReset:       "sıfırlandı",
			ResetsFormat:   "Sıfırlanma: %s",
			ResetsInFormat: "%s sonra sıfırlanır",
			PaceFormat:     "Bu hızla dolma: %s",
			AgoFormat:      "%s önce",
			DaysFormat:     "%sg",
			HoursFormat:    "%ssa",
			MinutesFormat:  "%sdk",
			LogsNote:       "Bu bilgisayarın kayıtlarından",
			NoLocalUsage:   "Bu bilgisayarda kullanım yok",
			NotifyFormat:   "%s dolunca bildir",
			On:             "Açık",
			Off:            "Kapalı",
			NoSystemAccess: "sistem izni yok",
			Unavailable:    "Okunamadı",
			NotUpdated:     "Güncellenemedi",
			Loading:        "Limitler okunuyor…",
			Details:        "Ayrıntılar",
		},
		Cards: turkishCards,
		BadgeTexts: map[persona.Badge]BadgeText{
			persona.CacheAlchemist:   {"Önbellek Simyacısı", "Bağlamın en az %90'ı önbellekten geldi."},
			persona.ContextHoarder:   {"Bağlam İstifçisi", "Turların en az %25'i 200 binden fazla token taşıdı."},
			persona.MidnightCompiler: {"Gece Derleyicisi", "En yoğun saatlerin gece yarısı ile 05.00 arası."},
			persona.ToolMaestro:      {"Araç Maestrosu", "Çağrıların en az %35'ini tek bir araç yaptı."},
			persona.SprintBurner:     {"Sprint Yakıcısı", "Harcamanın %40'ından fazlası tek bir günde yapıldı."},
		},
	},
}

// Unconfirmed, for a native speaker to review:
//   - cache "pêşbîr" (Wîkîferheng, Firefox): WordPress has "pêşhiş" and "bîrgeh"
//   - CacheHit "lêdan": only in WordPress; CacheMisses: no source found
//   - the gender of "amûr" (TopTool, ToolMaestro): feminine in journals and mostly
//     in Wikipedia, masculine in Wîkîferheng
//   - the wordplay in the badge names
//   - apostrophes before endings, as in "API'yê"
//   - the phrases of the usage limits, "Bixweber" (Auto), and "Hûrgulî"
//     (Details); the units of durations are those of CLDR
var kurmanji = &Locale{
	Code:    "kmr",
	decimal: ",", group: ".",
	thousand: "k", million: "M", billion: "B",
	percentLeading: true,
	months: [12]string{
		"Rêbendan", "Sibat", "Adar", "Nîsan", "Gulan", "Hezîran",
		"Tîrmeh", "Tebax", "Îlon", "Cotmeh", "Mijdar", "Berfanbar",
	},
	weekdays: [7]string{"Yşm", "Dşm", "Sşm", "Çşm", "Pşm", "Înî", "Şem"},
	Text: Text{
		MintmarkFormat:  "KURTEYA %s",
		ReportTitle:     "Rapora bikaranînê",
		APICost:         "mesref li gorî API'yê",
		CacheSaved:      "teserûfa pêşbîrê",
		CacheSurcharge:  "mesrefa zêde ya pêşbîrê",
		Output:          "derketin",
		CacheWrite:      "nivîsîna pêşbîrê",
		CacheRead:       "xwendina pêşbîrê",
		CacheHit:        "rêjeya lêdana pêşbîrê",
		CacheMisses:     "windakirina pêşbîrê",
		TopSession:      "danişîna herî biha",
		TopTurn:         "gera herî biha",
		TopModel:        "modela sereke",
		PeakContext:     "konteksta herî mezin",
		NoBadges:        "Di vê demê de tu nîşan nehatin bidestxistin.",
		EstimateNote:    "Li gorî bihayên API'yê texmîn e, ne fatûreya rastîn e.",
		PartialNote:     "~ mesrefên ku modelên bê biha tê de nînin nîşan dide.",
		Turn:            Noun{"ger", "ger"},
		Session:         Noun{"danişîn", "danişîn"},
		Overview:        "Nêrîna giştî",
		GeneratedFormat: "Hat çêkirin: %s",
		UpdatedFormat:   "Hat nûvekirin: %s",
		Live:            "Zindî",
		Disconnected:    "Girêdan qut bû",
		DailyUsage:      "Bikaranîna rojane",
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
		CostliestTurns:  "Gerên herî biha",
		Activity:        "Çalakî",
		ActiveDays:      "rojên çalak",
		CurrentStreak:   "rêza niha",
		LongestStreak:   "rêza herî dirêj",
		ProjectTrend:    "Çalakiya projeyan",
		HourlyActivity:  "Saetên rojê",
		Models:          "Model",
		Tools:           "Amûr",
		Projects:        "Proje",
		Less:            "kêm",
		More:            "zêde",
		Source:          "çavkanî",
		All:             "Hemû",
		AllProjects:     "Hemû proje",
		AllModels:       "Hemû model",
		Period:          "Dem",
		From:            "Destpêk",
		To:              "Dawî",
		Reset:           "Parzûnan rake",
		PreviousMonth:   "Meha berê",
		NextMonth:       "Meha dahatî",
		NoMatches:       "Tu bikaranîn li van parzûnan nayê.",
		Comparison:      "Berawirdkirina çavkaniyan",
		CostPerMillion:  "mesref ji bo 1M token",
		Compactions:     "kurtkirina kontekstê",
		CacheContext:    "Pêşbîr û kontekst",
		TokenMix:        "Dabeşbûna tokenan",
		Input:           "têketina bê pêşbîr",
		CacheTrend:      "Rêjeya lêdana pêşbîrê bi demê re",
		ContextSizes:    "Kontekst di her gerê de",
		LargestContexts: "Kontekstên herî mezin",
		ContextHistory:  "Kontekst di danişînê de",
		ShowMore:        "Zêdetir nîşan bide",
		BadgeScope:      "Nîşan tevahiya demê digirin û tenê li gorî çavkaniyê diguherin.",
		CardScope:       "Kart bêyî parzûnan tevahiya raporê digirin.",
		NeedsScript:     "Ji bo grafîk, tablo û parzûnan JavaScript pêwîst e.",
		Day:             Noun{"roj", "roj"},
		Limits: LimitText{
			Title:          "Sînorên bikaranînê",
			ShowInHeader:   "Di sernavê de nîşan bide",
			Auto:           "Bixweber",
			FiveHours:      "5 st",
			Daily:          "Rojane",
			Weekly:         "Heftane",
			HasReset:       "nûbûyî",
			ResetsFormat:   "Nû dibe: %s",
			ResetsInFormat: "Piştî %s nû dibe",
			PaceFormat:     "Bi vê lezê tije dibe: %s",
			AgoFormat:      "Berî %s",
			DaysFormat:     "%sr",
			HoursFormat:    "%sst",
			MinutesFormat:  "%sd",
			LogsNote:       "Ji tomarên vê komputerê",
			NoLocalUsage:   "Li vê komputerê bikaranîn tune",
			NotifyFormat:   "Li %s agahdar bike",
			On:             "Vekirî",
			Off:            "Girtî",
			NoSystemAccess: "destûra pergalê tune",
			Unavailable:    "Nehat xwendin",
			NotUpdated:     "Nehat nûvekirin",
			Loading:        "Sînor tên xwendin…",
			Details:        "Hûrgulî",
		},
		Cards: kurmanjiCards,
		BadgeTexts: map[persona.Badge]BadgeText{
			persona.CacheAlchemist:   {"Kîmyagerê Pêşbîrê", "Herî kêm %90 ji kontekstê ji pêşbîrê hat."},
			persona.ContextHoarder:   {"Embarkerê Kontekstê", "Herî kêm %25 ji geran ji 200k tokenan zêdetir bûn."},
			persona.MidnightCompiler: {"Berhevkarê Nîvê Şevê", "Herî zêde di navbera nîvê şevê û 05:00 de."},
			persona.ToolMaestro:      {"Maestroyê Amûran", "Amûrekê herî kêm %35 ji bangan kir."},
			persona.SprintBurner:     {"Şewitînerê Sprintê", "Ji %40 zêdetirê mesrefê di rojekê de çêbû."},
		},
	},
}

// Unconfirmed, for a native speaker to review:
//   - Context "کۆنتێکست" (Wikipedia, for pragmatics): ZKurd and WordPress have
//     "پێکهات", which is also the word for a component in Firefox
//   - Compactions "کورتکردنەوە", to shorten: for data compression, WordPress has "پەستاندن"
//   - CacheHit "لێدان": only in WordPress; CacheMisses and Turn: no source found
//   - the wordplay in the badge names
//   - Latin digits: CLDR prefers Arabic ones for ckb
//   - the phrases of the usage limits; CLDR has no Sorani units of durations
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
	weekdays: [7]string{"یەکشەممە", "دووشەممە", "سێشەممە", "چوارشەممە", "پێنجشەممە", "هەینی", "شەممە"},
	Text: Text{
		MintmarkFormat:  "پوختەی %s",
		ReportTitle:     "ڕاپۆرتی بەکارهێنان",
		APICost:         "تێچوو بەپێی نرخی API",
		CacheSaved:      "پاشەکەوتی حەشارگە",
		CacheSurcharge:  "تێچووی زیادەی حەشارگە",
		Output:          "دەرچوو",
		CacheWrite:      "نووسینی حەشارگە",
		CacheRead:       "خوێندنەوەی حەشارگە",
		CacheHit:        "ڕێژەی لێدانی حەشارگە",
		CacheMisses:     "لەدەستدانی حەشارگە",
		TopSession:      "گرانترین دانیشتن",
		TopTurn:         "گرانترین گەڕ",
		TopModel:        "بەکارهێنراوترین مۆدێل",
		PeakContext:     "گەورەترین کۆنتێکست",
		NoBadges:        "لەم ماوەیەدا هیچ نیشانەیەک بەدەست نەهات.",
		EstimateNote:    "بەپێی نرخی API خەمڵێنراوە، پسووڵەی ڕاستەقینە نییە.",
		PartialNote:     "نیشانەی ~ واتە مۆدێلە بێ نرخەکان لە تێچووەکەدا نین.",
		Turn:            Noun{"گەڕ", "گەڕ"},
		Session:         Noun{"دانیشتن", "دانیشتن"},
		Overview:        "پوختەی گشتی",
		GeneratedFormat: "دروستکراوە: %s",
		UpdatedFormat:   "بەڕۆژکرایەوە: %s",
		Live:            "ڕاستەوخۆ",
		Disconnected:    "پەیوەندی پچڕا",
		DailyUsage:      "بەکارهێنانی ڕۆژانە",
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
		CostliestTurns:  "گرانترین گەڕەکان",
		Activity:        "چالاکی",
		ActiveDays:      "ڕۆژی چالاک",
		CurrentStreak:   "زنجیرەی ئێستا",
		LongestStreak:   "درێژترین زنجیرە",
		ProjectTrend:    "چالاکیی پڕۆژەکان",
		HourlyActivity:  "کاتژمێرەکانی ڕۆژ",
		Models:          "مۆدێلەکان",
		Tools:           "ئامرازەکان",
		Projects:        "پڕۆژەکان",
		Less:            "کەم",
		More:            "زۆر",
		Source:          "سەرچاوە",
		All:             "هەموو",
		AllProjects:     "هەموو پڕۆژەکان",
		AllModels:       "هەموو مۆدێلەکان",
		Period:          "ماوە",
		From:            "دەستپێک",
		To:              "کۆتایی",
		Reset:           "پاڵاوتنەکان لابە",
		PreviousMonth:   "مانگی پێشوو",
		NextMonth:       "مانگی داهاتوو",
		NoMatches:       "هیچ بەکارهێنانێک لەگەڵ ئەم پاڵاوتنانە ناگونجێت.",
		Comparison:      "بەراوردی سەرچاوەکان",
		CostPerMillion:  "تێچوو بۆ \u20661M\u2069 تۆکن",
		Compactions:     "کورتکردنەوەی کۆنتێکست",
		CacheContext:    "حەشارگە و کۆنتێکست",
		TokenMix:        "دابەشبوونی تۆکن",
		Input:           "تێخستەی بێ حەشارگە",
		CacheTrend:      "ڕێژەی لێدانی حەشارگە بە تێپەڕبوونی کات",
		ContextSizes:    "کۆنتێکست لە هەر گەڕێکدا",
		LargestContexts: "گەورەترین کۆنتێکستەکان",
		ContextHistory:  "کۆنتێکست لە ماوەی دانیشتندا",
		ShowMore:        "زیاتر پیشان بدە",
		BadgeScope:      "نیشانەکان هەموو ماوەکە دەگرنەوە و تەنها بەپێی سەرچاوە دەگۆڕێن.",
		CardScope:       "کارتەکان هەموو ڕاپۆرتەکە دەگرنەوە، بەبێ پاڵاوتنەکان.",
		NeedsScript:     "هێڵکاری، خشتە و پاڵاوتنەکان پێویستیان بە جاڤاسکریپتە.",
		Day:             Noun{"ڕۆژ", "ڕۆژ"},
		Limits: LimitText{
			Title:          "سنوورەکانی بەکارهێنان",
			ShowInHeader:   "لە سەرپەڕە پیشانی بدە",
			Auto:           "خۆکار",
			FiveHours:      "\u20665\u2069 کاتژمێر",
			Daily:          "ڕۆژانە",
			Weekly:         "هەفتانە",
			HasReset:       "نوێبووەوە",
			ResetsFormat:   "نوێ دەبێتەوە: %s",
			ResetsInFormat: "دوای %s نوێ دەبێتەوە",
			PaceFormat:     "بەم خێراییە پڕ دەبێتەوە: %s",
			AgoFormat:      "پێش %s",
			DaysFormat:     "%s ڕۆژ",
			HoursFormat:    "%s کاتژمێر",
			MinutesFormat:  "%s خولەک",
			LogsNote:       "لە تۆمارەکانی ئەم کۆمپیوتەرەوە",
			NoLocalUsage:   "لەم کۆمپیوتەرەدا بەکارهێنان نییە",
			NotifyFormat:   "لە %s ئاگادارم بکەرەوە",
			On:             "چالاک",
			Off:            "ناچالاک",
			NoSystemAccess: "ڕێپێدانی سیستەم نییە",
			Unavailable:    "نەخوێندرایەوە",
			NotUpdated:     "بەڕۆژ نەکرایەوە",
			Loading:        "سنوورەکان دەخوێندرێنەوە…",
			Details:        "وردەکاری",
		},
		Cards: soraniCards,
		BadgeTexts: map[persona.Badge]BadgeText{
			persona.CacheAlchemist:   {"کیمیاگەری حەشارگە", "لانیکەم \u206690%\u2069 لە کۆنتێکست لە حەشارگەوە هات."},
			persona.ContextHoarder:   {"کۆکەرەوەی کۆنتێکست", "لانیکەم \u206625%\u2069 لە گەڕەکان زیاتر لە \u2066200k\u2069 تۆکنیان هەبوو."},
			persona.MidnightCompiler: {"کۆمپایلەری نیوەشەو", "زۆرترین چالاکی لە نێوان نیوەشەو و \u206605:00\u2069."},
			persona.ToolMaestro:      {"مایسترۆی ئامرازەکان", "یەک ئامراز لانیکەم \u206635%\u2069 لە بانگکردنەکانی ئەنجام دا."},
			persona.SprintBurner:     {"سووتێنەری سپرینت", "زیاتر لە \u206640%\u2069 لە تێچوو لە یەک ڕۆژدا بوو."},
		},
	},
}
