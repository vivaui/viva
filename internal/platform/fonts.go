package platform

// FontFamilyInfo describes an installed font family using objective traits
// reported by the operating system.
type FontFamilyInfo struct {
	Name        string
	IsMonospace bool
	IsSymbol    bool
	SupportsCJK bool
}
