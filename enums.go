package newsapi

// Language is a two-letter ISO 639-1 code of a language, as accepted by the
// language parameter. The constants list the languages the API documents; the
// zero value means "do not filter by language".
type Language string

// Languages supported by the API.
const (
	LanguageArabic     Language = "ar"
	LanguageGerman     Language = "de"
	LanguageEnglish    Language = "en"
	LanguageSpanish    Language = "es"
	LanguageFrench     Language = "fr"
	LanguageHebrew     Language = "he"
	LanguageItalian    Language = "it"
	LanguageDutch      Language = "nl"
	LanguageNorwegian  Language = "no"
	LanguagePortuguese Language = "pt"
	LanguageRussian    Language = "ru"
	LanguageSwedish    Language = "sv"
	LanguageUrdu       Language = "ud" // The API identifies Urdu as "ud".
	LanguageChinese    Language = "zh"
)

// Country is a two-letter ISO 3166-1 code of a country, as accepted by the
// country parameter. The constants list the countries the API documents for
// the sources endpoint; the zero value means "do not filter by country".
type Country string

// Countries supported by the API.
const (
	CountryUnitedArabEmirates Country = "ae"
	CountryArgentina          Country = "ar"
	CountryAustria            Country = "at"
	CountryAustralia          Country = "au"
	CountryBelgium            Country = "be"
	CountryBulgaria           Country = "bg"
	CountryBrazil             Country = "br"
	CountryCanada             Country = "ca"
	CountrySwitzerland        Country = "ch"
	CountryChina              Country = "cn"
	CountryColombia           Country = "co"
	CountryCuba               Country = "cu"
	CountryCzechia            Country = "cz"
	CountryGermany            Country = "de"
	CountryEgypt              Country = "eg"
	CountryFrance             Country = "fr"
	CountryUnitedKingdom      Country = "gb"
	CountryGreece             Country = "gr"
	CountryHongKong           Country = "hk"
	CountryHungary            Country = "hu"
	CountryIndonesia          Country = "id"
	CountryIreland            Country = "ie"
	CountryIsrael             Country = "il"
	CountryIndia              Country = "in"
	CountryItaly              Country = "it"
	CountryJapan              Country = "jp"
	CountrySouthKorea         Country = "kr"
	CountryLithuania          Country = "lt"
	CountryLatvia             Country = "lv"
	CountryMorocco            Country = "ma"
	CountryMexico             Country = "mx"
	CountryMalaysia           Country = "my"
	CountryNigeria            Country = "ng"
	CountryNetherlands        Country = "nl"
	CountryNorway             Country = "no"
	CountryNewZealand         Country = "nz"
	CountryPhilippines        Country = "ph"
	CountryPoland             Country = "pl"
	CountryPortugal           Country = "pt"
	CountryRomania            Country = "ro"
	CountrySerbia             Country = "rs"
	CountryRussia             Country = "ru"
	CountrySaudiArabia        Country = "sa"
	CountrySweden             Country = "se"
	CountrySingapore          Country = "sg"
	CountrySlovenia           Country = "si"
	CountrySlovakia           Country = "sk"
	CountryThailand           Country = "th"
	CountryTurkey             Country = "tr"
	CountryTaiwan             Country = "tw"
	CountryUkraine            Country = "ua"
	CountryUnitedStates       Country = "us"
	CountryVenezuela          Country = "ve"
	CountrySouthAfrica        Country = "za"
)

// Category is the type of news a source publishes, as accepted by the
// category parameter. The zero value means "do not filter by category".
type Category string

// Categories supported by the API.
const (
	CategoryBusiness      Category = "business"
	CategoryEntertainment Category = "entertainment"
	CategoryGeneral       Category = "general"
	CategoryHealth        Category = "health"
	CategoryScience       Category = "science"
	CategorySports        Category = "sports"
	CategoryTechnology    Category = "technology"
)

// SortBy is the order in which the everything endpoint sorts articles. The
// zero value means the API's default, [SortByPublishedAt].
type SortBy string

// Sort orders supported by the everything endpoint.
const (
	SortByRelevancy   SortBy = "relevancy"   // Articles most closely related to the query first.
	SortByPopularity  SortBy = "popularity"  // Articles from popular sources and publishers first.
	SortByPublishedAt SortBy = "publishedAt" // Newest articles first.
)

// SearchField is an article field that the everything endpoint can restrict a
// search to. The zero value of a slice means "search all fields".
type SearchField string

// Search fields supported by the everything endpoint.
const (
	SearchFieldTitle       SearchField = "title"
	SearchFieldDescription SearchField = "description"
	SearchFieldContent     SearchField = "content"
)
