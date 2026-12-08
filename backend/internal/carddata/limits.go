package carddata

const (
	MaxBlocksPerCard = 20
	MaxBlockIDLen    = 64
	MaxBlockTitleLen = 200
	MaxBlockTextLen  = 5000
)

const (
	BlockFieldTitle = "title"
	BlockFieldText  = "text"
)

const (
	DefaultPalette = "light"
	DefaultFont    = "sans"
)

var ValidBlockTypes = map[string]bool{
	"hero":     true,
	"about":    true,
	"results":  true,
	"reviews":  true,
	"contacts": true,
	"gallery":  true,
	"cta":      true,
}

var ValidPalettes = map[string]bool{
	"light": true,
	"dark":  true,
	"warm":  true,
}

var ValidFonts = map[string]bool{
	"sans":  true,
	"serif": true,
}