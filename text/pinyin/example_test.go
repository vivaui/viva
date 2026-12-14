package pinyin_test

import (
	"fmt"

	"github.com/vivaui/viva/text/pinyin"
)

// A host named 北京生产服务器 is found by its initials and by its syllables.
func ExampleMatch() {
	for _, keyword := range []string{"bj", "beijing", "sc", "shengchan", "fwq", "bjsc"} {
		fmt.Println(keyword, pinyin.Match("北京生产服务器", keyword))
	}
	// Output:
	// bj true
	// beijing true
	// sc true
	// shengchan true
	// fwq true
	// bjsc true
}
