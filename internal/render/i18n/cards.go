package i18n

// CardText holds the texts of the mintmark cards.
type CardText struct {
	MintName, Others string

	IntroTitle, IntroAccent, IntroHint string

	TotalKicker, TotalVerb, PerTurn string

	TopKicker, RecordLabel                                      string
	FactTokens, FactShare, FactTurns, FactCost, FactCache       string
	RemarkOnly, RemarkMultipleFormat, RemarkShareFormat         string
	GuessKicker, GuessLine1, GuessLine2, GuessLine3             string
	GuessHint, GuessNext                                        string
	AwardsTitle, AnswerFormat                                   string
	Luxury, LuxuryNote, Marathon, MarathonNote                  string
	Memory, MemoryNote, Guest, GuestNote                        string
	PersonaKicker, PersonaNone, NightShift, NightNote           string
	Loyalty, LoyaltyNoteFormat, MemoryPower, MemoryPowerNote    string
	ClockNote                                                   string
	ReceiptTitle, WithoutCache, CacheDiscount, AmountDue        string
	Discount, ReceiptThanks, ReceiptRemarkFormat                string
	LibraryKicker, LibraryTitle, SpineFormat, ThinBook          string
	LibraryRemark, LibraryNote1, LibraryNote2                   string
	ShareKicker, Burned, Saved, PersonaLabel, ShareAsk          string
	SummaryTitleFormat, SummaryLine1, SummaryLine2, Spent       string
	LeaderFormat, TotalCost, CostliestFormat, SavingsRateFormat string

	// Banknotes. The unit follows the abbreviated number.
	CacheWord, NoteTitle, NoteOnes, NoteThousands, NoteMillions, NoteBillions string
	NoteNight, NoteDay, NoteDirectorFormat, NoteDirector, NoteCache           string
	CityOne, CityTwo, CityThree, CityFour, CityNote, NoteLegal                string

	// Cards about models and tools.
	BusiestDay, ModelsTitle, CoinFormat, ModelOnly, MintsKicker string

	// Used instead of Saved and CacheDiscount if caching cost more than it saved.
	Surcharge, CacheSurcharge string

	// Gallery controls. Name is the name of the feature in all languages.
	Name, Open, Close, Previous, Next  string
	Copy, Copied, CopyFailed, Download string
}

var englishCards = CardText{
	MintName: "TOKEN MINT", Others: "Others",
	IntroTitle: "Your tokens", IntroAccent: "where did they go?", IntroHint: "Your story is ready, swipe →",
	TotalKicker: "Total burn", TotalVerb: "tokens burned.", PerTurn: "tokens per turn",
	TopKicker: "Your number one, on repeat", RecordLabel: "BURNMINT RECORDS",
	FactTokens: "Tokens", FactShare: "Share of total", FactTurns: "Turns", FactCost: "Cost", FactCache: "Cache hit rate",
	RemarkOnly:           "The only project of this period.",
	RemarkMultipleFormat: "%s times everything else combined.",
	RemarkShareFormat:    "The others share the remaining %s.",
	GuessKicker:          "Your turn, take a guess",
	GuessLine1:           "Which project", GuessLine2: "had the single", GuessLine3: "costliest turn?",
	GuessHint: "Hint: it may not be the one with the most turns.", GuessNext: "Answer on the next card →",
	AwardsTitle: "Award show", AnswerFormat: "Correct answer: %s.",
	Luxury: "Luxury Tier", LuxuryNote: "for a single turn",
	Marathon: "Marathoner", MarathonNote: "turns in the longest session",
	Memory: "Memory Master", MemoryNote: "cache hit rate",
	Guest: "Guest Star", GuestNote: "turns were enough",
	PersonaKicker: "Your user persona", PersonaNone: "No badge yet",
	NightShift: "Night shift", NightNote: "Projects last active between midnight and 5 am",
	Loyalty: "True to one love", LoyaltyNoteFormat: "Largest share of tokens: %s",
	MemoryPower: "Memory power", MemoryPowerNote: "Overall cache hit rate",
	ClockNote:    "Times show when each project was last active.",
	ReceiptTitle: "Check, please.", WithoutCache: "Without cache", CacheDiscount: "Cache discount",
	AmountDue: "AMOUNT DUE", Discount: "OFF", ReceiptThanks: "Tip the cache. Come again.",
	ReceiptRemarkFormat: "Without the cache, the bill would be %s times as high.",
	LibraryKicker:       "If it were books", LibraryTitle: "novels' worth.",
	SpineFormat: "Novels per spine ≈ %s", ThinBook: "← one very thin book",
	LibraryRemark: "Mostly the same pages, read again and again.",
	LibraryNote1:  "Rough math: 1 token ≈ 0.75 English words,", LibraryNote2: "1 novel ≈ 100,000 words.",
	ShareKicker: "The shareable summary", Burned: "tokens burned", Saved: "Saved",
	PersonaLabel: "Your persona", ShareAsk: "What's yours?",
	SummaryTitleFormat: "Your %s Usage Summary", SummaryLine1: "You made your", SummaryLine2: "tokens talk.",
	Spent: "tokens spent", LeaderFormat: "%s leads the way", TotalCost: "Total cost",
	CostliestFormat: "Costliest: %s", SavingsRateFormat: "%s times what you spent",
	CacheWord:          "Cache",
	NoteTitle:          "Token banknote",
	NoteOnes:           "TOKENS",
	NoteThousands:      "THOUSAND TOKENS",
	NoteMillions:       "MILLION TOKENS",
	NoteBillions:       "BILLION TOKENS",
	NoteNight:          "Valid in the hands of night owls.",
	NoteDay:            "Valid in the hands of token burners.",
	NoteDirectorFormat: "%s, Mint Director",
	NoteDirector:       "Mint Director",
	NoteCache:          "Cache, Chief Saver",
	CityOne:            "ONE BUILDING, ONE CITY",
	CityTwo:            "TWO BUILDINGS, ONE CITY",
	CityThree:          "THREE BUILDINGS, ONE CITY",
	CityFour:           "FOUR BUILDINGS, ONE CITY",
	CityNote:           "Each building is as tall as the tokens it burned.",
	NoteLegal:          "Not legal tender anywhere. Except in the cache.",
	Surcharge:          "Surcharge", CacheSurcharge: "Cache surcharge",
	BusiestDay: "Busiest day", ModelsTitle: "Models compared", CoinFormat: "One coin ≈ %s of all tokens",
	ModelOnly: "The only model of this period.", MintsKicker: "Two mints, side by side",
	Open: "Open your MintMark",
	Name: "MintMark", Copy: "Copy", Copied: "Copied", CopyFailed: "Copying failed", Download: "Download",
	Close:    "Close",
	Previous: "Previous card", Next: "Next card",
}

var turkishCards = CardText{
	MintName: "TOKEN DARPHANESİ", Others: "Diğerleri",
	IntroTitle: "Tokenların", IntroAccent: "nereye gitti?", IntroHint: "Hikâyen hazır, kaydır →",
	TotalKicker: "Toplam yakım", TotalVerb: "token yaktın.", PerTurn: "tur başına token",
	TopKicker: "Bir numaran, tekrar tekrar", RecordLabel: "BURNMINT PLAKÇILIK",
	FactTokens: "Token", FactShare: "Toplamdaki payı", FactTurns: "Tur sayısı", FactCost: "Maliyet", FactCache: "Önbellek isabeti",
	RemarkOnly:           "Bu dönemin tek projesi.",
	RemarkMultipleFormat: "Diğer her şeyin toplamının %s katı.",
	RemarkShareFormat:    "Diğerlerinin payı: %s.",
	GuessKicker:          "Sıra sende, tahmin et",
	GuessLine1:           "Hangi projede", GuessLine2: "tek bir tur", GuessLine3: "en pahalıydı?",
	GuessHint: "İpucu: en çok tur atan proje olmayabilir.", GuessNext: "Cevap sıradaki kartta →",
	AwardsTitle: "Ödül töreni", AnswerFormat: "Doğru cevap: %s.",
	Luxury: "Lüks Segment", LuxuryNote: "tek turda, en pahalısı",
	Marathon: "Maratoncu", MarathonNote: "tur ile en uzun koşu",
	Memory: "Hafıza Ustası", MemoryNote: "önbellek isabeti",
	Guest: "Konuk Oyuncu", GuestNote: "turda sahneden indi",
	PersonaKicker: "Kullanıcı kişiliğin", PersonaNone: "Henüz rozet yok",
	NightShift: "Gece mesaisi", NightNote: "Son etkinliği gece yarısı ile 05.00 arasında olan projeler",
	Loyalty: "Tek aşka sadakat", LoyaltyNoteFormat: "Tokenlarda en büyük pay: %s",
	MemoryPower: "Hafıza gücü", MemoryPowerNote: "Genel önbellek isabeti",
	ClockNote:    "Saatler, her projenin son etkinlik zamanıdır.",
	ReceiptTitle: "Hesap lütfen.", WithoutCache: "Önbelleksiz tutar", CacheDiscount: "Önbellek indirimi",
	AmountDue: "ÖDENECEK", Discount: "İNDİRİM", ReceiptThanks: "Bahşiş önbelleğe. Yine bekleriz.",
	ReceiptRemarkFormat: "Önbellek olmasa hesap %s katı olurdu.",
	LibraryKicker:       "Kitaba dökseydik", LibraryTitle: "roman ederdi.",
	SpineFormat: "Her kitap sırtı ≈ %s roman", ThinBook: "← incecik tek bir kitap",
	LibraryRemark: "Çoğu aynı sayfaların tekrar tekrar okunması.",
	LibraryNote1:  "Kaba hesap: 1 token ≈ 0,75 İngilizce kelime,", LibraryNote2: "1 roman ≈ 100 bin kelime.",
	ShareKicker: "Paylaşıma hazır özet", Burned: "token yakıldı", Saved: "Tasarruf",
	PersonaLabel: "Kişiliğin", ShareAsk: "Seninki ne?",
	SummaryTitleFormat: "%s Kullanım Özetin", SummaryLine1: "Tokenları", SummaryLine2: "konuşturdun.",
	Spent: "token harcadın", LeaderFormat: "Zirvede %s var", TotalCost: "Toplam maliyet",
	CostliestFormat: "En pahalısı %s", SavingsRateFormat: "Harcadığının %s katı",
	CacheWord:          "Önbellek",
	NoteTitle:          "Token banknotu",
	NoteOnes:           "TOKEN",
	NoteThousands:      "BİN TOKEN",
	NoteMillions:       "MİLYON TOKEN",
	NoteBillions:       "MİLYAR TOKEN",
	NoteNight:          "Gece kuşlarının elinde geçerlidir.",
	NoteDay:            "Token yakanların elinde geçerlidir.",
	NoteDirectorFormat: "%s, Darphane Müdürü",
	NoteDirector:       "Darphane Müdürü",
	NoteCache:          "Önbellek, Baş Tasarrufçu",
	CityOne:            "TEK BİNA, TEK ŞEHİR",
	CityTwo:            "İKİ BİNA, TEK ŞEHİR",
	CityThree:          "ÜÇ BİNA, TEK ŞEHİR",
	CityFour:           "DÖRT BİNA, TEK ŞEHİR",
	CityNote:           "Her binanın boyu, yaktığı token kadar.",
	NoteLegal:          "Hiçbir yerde geçmez. Önbellek hariç.",
	Surcharge:          "Ek ücret", CacheSurcharge: "Önbellek ek ücreti",
	BusiestDay: "En yoğun gün", ModelsTitle: "Model karşılaştırması", CoinFormat: "Bir madeni para ≈ tokenlarda %s pay",
	ModelOnly: "Bu dönemin tek modeli.", MintsKicker: "İki darphane yan yana",
	Open: "Özetini aç",
	Name: "MintMark", Copy: "Kopyala", Copied: "Kopyalandı", CopyFailed: "Kopyalanamadı", Download: "İndir",
	Close:    "Kapat",
	Previous: "Önceki kart", Next: "Sonraki kart",
}

// Unconfirmed, for a native speaker to review: NoteCache ("serteserûfkar" is
// coined), GuessHint ("alîkarî" means help; WordPress has "şîret" for hint),
// NoteMillions and NoteBillions (Wîkîferheng prefers "milyon" and "milyar"),
// CoinFormat (Wîkîferheng has "sîke" for a coin only as a translation; "sike" is
// a mint), MintsKicker and CopyFailed (no source found), and the wordplay in
// RecordLabel, NoteDay, and SummaryLine1 and 2.
var kurmanjiCards = CardText{
	MintName: "DERBXANEYA TOKENAN", Others: "Yên din",
	IntroTitle: "Tokenên te", IntroAccent: "çûn ku derê?", IntroHint: "Çîroka te amade ye, bikişîne →",
	TotalKicker: "Şewata giştî", TotalVerb: "token te şewitandin.", PerTurn: "token ji bo her gerê",
	TopKicker: "Hejmara te ya yekem, dîsa û dîsa", RecordLabel: "PLAKÊN BURNMINT",
	FactTokens: "Token", FactShare: "Para ji giştî", FactTurns: "Hejmara geran", FactCost: "Mesref", FactCache: "Rêjeya cache'ê",
	RemarkOnly:           "Projeya yekane ya vê demê.",
	RemarkMultipleFormat: "%s qat ji hemû yên din bi hev re.",
	RemarkShareFormat:    "Para yên din: %s.",
	GuessKicker:          "Dora te ye, texmîn bike",
	GuessLine1:           "Di kîjan projeyê de", GuessLine2: "gerek bi tenê", GuessLine3: "herî biha bû?",
	GuessHint: "Alîkarî: dibe ku ne ya bi herî zêde geran be.", GuessNext: "Bersiv di karta bê de ye →",
	AwardsTitle: "Şeva xelatan", AnswerFormat: "Bersiva rast: %s.",
	Luxury: "Asta Luks", LuxuryNote: "ji bo gerek bi tenê",
	Marathon: "Maratonvan", MarathonNote: "ger di danişînekê de",
	Memory: "Hostayê Bîrê", MemoryNote: "rêjeya cache'ê",
	Guest: "Mêvanê Taybet", GuestNote: "ger, paşê ji dikê daket",
	PersonaKicker: "Kesayetiya te", PersonaNone: "Hê nîşan tune",
	NightShift: "Xebata şevê", NightNote: "Projeyên ku dawî di navbera nîvê şevê û 05:00 de çalak bûn",
	Loyalty: "Dilsozî", LoyaltyNoteFormat: "Para herî mezin a tokenan: %s",
	MemoryPower: "Hêza bîrê", MemoryPowerNote: "Rêjeya giştî ya cache'ê",
	ClockNote:    "Dem çalakiya dawî ya her projeyê nîşan didin.",
	ReceiptTitle: "Hesab, ji kerema xwe.", WithoutCache: "Bê cache", CacheDiscount: "Daxistina cache'ê",
	AmountDue: "DIVÊ BÊ DAYÎN", Discount: "DAXISTIN", ReceiptThanks: "Bexşîş ji cache'ê re. Dîsa werin.",
	ReceiptRemarkFormat: "Bê cache hesab dê %s qat bûya.",
	LibraryKicker:       "Heke pirtûk bûna", LibraryTitle: "roman dibûn.",
	SpineFormat: "Her pişta pirtûkê ≈ %s roman", ThinBook: "← pirtûkeke pir zirav",
	LibraryRemark: "Piranî heman rûpel, dîsa û dîsa têne xwendin.",
	LibraryNote1:  "Hesabê texmînî: 1 token ≈ 0,75 peyvên îngilîzî,", LibraryNote2: "1 roman ≈ 100 hezar peyv.",
	ShareKicker: "Kurteya ji bo parvekirinê", Burned: "token şewitîn", Saved: "Teserûf",
	PersonaLabel: "Kesayetiya te", ShareAsk: "Ya te çi ye?",
	SummaryTitleFormat: "Kurteya bikaranîna %s", SummaryLine1: "Te token", SummaryLine2: "dan axaftin.",
	Spent: "token te xerc kirin", LeaderFormat: "%s li pêş e", TotalCost: "Mesrefa giştî",
	CostliestFormat: "Herî biha: %s", SavingsRateFormat: "%s qatê mesrefa te",
	CacheWord:          "Cache",
	NoteTitle:          "Banknota tokenan",
	NoteOnes:           "TOKEN",
	NoteThousands:      "HEZAR TOKEN",
	NoteMillions:       "MÎLYON TOKEN",
	NoteBillions:       "MÎLYAR TOKEN",
	NoteNight:          "Di destê çivîkên şevê de derbasdar e.",
	NoteDay:            "Di destê tokenşewitînan de derbasdar e.",
	NoteDirectorFormat: "%s, Rêveberê Derbxaneyê",
	NoteDirector:       "Rêveberê Derbxaneyê",
	NoteCache:          "Cache, Serteserûfkar",
	CityOne:            "YEK AVAHÎ, YEK BAJAR",
	CityTwo:            "DU AVAHÎ, YEK BAJAR",
	CityThree:          "SÊ AVAHÎ, YEK BAJAR",
	CityFour:           "ÇAR AVAHÎ, YEK BAJAR",
	CityNote:           "Her avahî bi qasî tokenên ku şewitandine bilind e.",
	NoteLegal:          "Li tu derê derbas nabe. Ji bilî cache'ê.",
	Surcharge:          "Mesrefa zêde", CacheSurcharge: "Mesrefa zêde ya cache'ê",
	BusiestDay: "Roja herî çalak", ModelsTitle: "Berawirdkirina modelan", CoinFormat: "Her sîke ≈ %s ji hemû tokenan",
	ModelOnly: "Modela yekane ya vê demê.", MintsKicker: "Du derbxane li kêleka hev",
	Open: "Kurteya xwe veke",
	Name: "MintMark", Copy: "Kopî bike", Copied: "Hat kopîkirin", CopyFailed: "Nehat kopîkirin", Download: "Daxîne",
	Close:    "Bigire",
	Previous: "Karta berê", Next: "Karta bê",
}

// Unconfirmed, for a native speaker to review: RecordLabel (not translated),
// GuessHint ("یارمەتی" means help), NoteCache, NoteDay, MintsKicker and
// CopyFailed (no source found), and the wordplay in SummaryLine1 and 2.
var soraniCards = CardText{
	MintName: "دراوخانەی تۆکن", Others: "ئەوانی تر",
	IntroTitle: "تۆکنەکانت", IntroAccent: "بۆ کوێ ڕۆیشتن؟", IntroHint: "چیرۆکەکەت ئامادەیە، ڕایبکێشە ←",
	TotalKicker: "کۆی سووتان", TotalVerb: "تۆکنت سووتاند.", PerTurn: "تۆکن بۆ هەر گەڕێک",
	TopKicker: "ژمارە یەکی تۆ، دووبارە و دووبارە", RecordLabel: "BURNMINT RECORDS",
	FactTokens: "تۆکن", FactShare: "پشک لە کۆی گشتی", FactTurns: "ژمارەی گەڕەکان", FactCost: "تێچوو", FactCache: "ڕێژەی حەشارگە",
	RemarkOnly:           "تاکە پڕۆژەی ئەم ماوەیە.",
	RemarkMultipleFormat: "%s هێندەی هەموو ئەوانی تر پێکەوە.",
	RemarkShareFormat:    "پشکی ئەوانی تر: %s.",
	GuessKicker:          "نۆرەی تۆیە، مەزەندە بکە",
	GuessLine1:           "لە کام پڕۆژەدا", GuessLine2: "تاکە گەڕێک", GuessLine3: "لە هەمووی گرانتر بوو؟",
	GuessHint: "یارمەتی: لەوانەیە ئەوە نەبێت کە زۆرترین گەڕی هەیە.", GuessNext: "وەڵام لە کارتی داهاتوودایە ←",
	AwardsTitle: "شەوی خەڵاتەکان", AnswerFormat: "وەڵامی دروست: %s.",
	Luxury: "ئاستی لوکس", LuxuryNote: "بۆ تاکە گەڕێک",
	Marathon: "ڕاکەری ماراسۆن", MarathonNote: "گەڕ لە یەک دانیشتندا",
	Memory: "وەستای بیرگە", MemoryNote: "ڕێژەی حەشارگە",
	Guest: "میوانی تایبەت", GuestNote: "گەڕ، پاشان لە شانۆ دابەزی",
	PersonaKicker: "کەسایەتیی بەکارهێنەریت", PersonaNone: "هێشتا نیشانە نییە",
	NightShift: "شەوکاری", NightNote: "ئەو پڕۆژانەی دوا چالاکییان لە نێوان نیوەشەو و \u206605:00\u2069 بووە",
	Loyalty: "دڵسۆزی", LoyaltyNoteFormat: "گەورەترین پشکی تۆکن: %s",
	MemoryPower: "هێزی بیرگە", MemoryPowerNote: "ڕێژەی گشتیی حەشارگە",
	ClockNote:    "کاتەکان دوا چالاکیی هەر پڕۆژەیەک پیشان دەدەن.",
	ReceiptTitle: "حیساب، تکایە.", WithoutCache: "بەبێ حەشارگە", CacheDiscount: "داشکاندنی حەشارگە",
	AmountDue: "بڕی پارەدان", Discount: "داشکاندن", ReceiptThanks: "بەخشیش بۆ حەشارگە. دیسان وەرنەوە.",
	ReceiptRemarkFormat: "بەبێ حەشارگە، حیسابەکە %s هێندە دەبوو.",
	LibraryKicker:       "ئەگەر کتێب بوایە", LibraryTitle: "ڕۆمان دەبوو.",
	SpineFormat: "هەر کتێبێک ≈ %s ڕۆمان", ThinBook: "→ یەک کتێبی زۆر تەنک",
	LibraryRemark: "زۆربەی هەمان لاپەڕەن، دووبارە و دووبارە خوێندراونەتەوە.",
	LibraryNote1:  "ژماردنی نزیکەیی: \u20661\u2069 تۆکن ≈ \u20660.75\u2069 وشەی ئینگلیزی،", LibraryNote2: "\u20661\u2069 ڕۆمان ≈ \u2066100\u2069 هەزار وشە.",
	ShareKicker: "پوختەی هاوبەشکردن", Burned: "تۆکن سووتا", Saved: "پاشەکەوت",
	PersonaLabel: "کەسایەتیی تۆ", ShareAsk: "هی تۆ چییە؟",
	SummaryTitleFormat: "پوختەی بەکارهێنانی %s", SummaryLine1: "تۆکنەکانت", SummaryLine2: "هێنایە قسە.",
	Spent: "تۆکنت خەرج کرد", LeaderFormat: "%s لە پێشەوەیە", TotalCost: "کۆی تێچوو",
	CostliestFormat: "گرانترین: %s", SavingsRateFormat: "%s هێندەی خەرجییەکەت",
	CacheWord:          "حەشارگە",
	NoteTitle:          "پارەی تۆکن",
	NoteOnes:           "تۆکن",
	NoteThousands:      "هەزار تۆکن",
	NoteMillions:       "ملیۆن تۆکن",
	NoteBillions:       "ملیار تۆکن",
	NoteNight:          "لە دەستی شەونشینان کاری پێ دەکرێت.",
	NoteDay:            "لە دەستی تۆکن‌سووتێنان کاری پێ دەکرێت.",
	NoteDirectorFormat: "%s، بەڕێوەبەری دراوخانە",
	NoteDirector:       "بەڕێوەبەری دراوخانە",
	NoteCache:          "حەشارگە، سەرۆکی پاشەکەوت",
	CityOne:            "یەک باڵەخانە، یەک شار",
	CityTwo:            "دوو باڵەخانە، یەک شار",
	CityThree:          "سێ باڵەخانە، یەک شار",
	CityFour:           "چوار باڵەخانە، یەک شار",
	CityNote:           "بەرزیی هەر باڵەخانەیەک بەقەد ئەو تۆکنانەیە کە سووتاندوویەتی.",
	NoteLegal:          "لە هیچ شوێنێک کاری پێ ناکرێت. جگە لە حەشارگە.",
	Surcharge:          "تێچووی زیادە", CacheSurcharge: "تێچووی زیادەی حەشارگە",
	BusiestDay: "چالاکترین ڕۆژ", ModelsTitle: "بەراوردی مۆدێلەکان", CoinFormat: "هەر سکەیەک ≈ %s لە هەموو تۆکنەکان",
	ModelOnly: "تاکە مۆدێلی ئەم ماوەیە.", MintsKicker: "دوو دراوخانە لە تەنیشت یەک",
	Open: "پوختەکەت بکەرەوە",
	Name: "MintMark", Copy: "لەبەرگرتنەوە", Copied: "لەبەرگیرا", CopyFailed: "نەتوانرا لەبەر بگیرێتەوە", Download: "داگرتن",
	Close:    "داخستن",
	Previous: "کارتی پێشوو", Next: "کارتی داهاتوو",
}
