package componentdemo

import "github.com/vivaui/viva/ui/pagination"

// An example owns the controls it creates, including callbacks that point
// back to it. Keep that cycle local so retiring the example releases both
// sides. The pointer on State keeps State comparable and leaves canvas-only
// examples without this storage.
type exampleModels struct {
	accordion            *accordionDemo
	alert                *alertDemo
	anchor               *anchorDemo
	aspectRatio          *aspectRatioDemo
	attachment           *attachmentDemo
	autocomplete         *autocompleteDemo
	avatar               *avatarDemo
	breadcrumb           *breadcrumbDemo
	buttonGroupOverviews []*buttonGroupOverviewDemo
	calendar             *calendarDemo
	card                 *cardDemo
	carousel             *carouselDemo
	collapsible          *collapsibleDemo
	command              *commandDemo
	comment              *commentDemo
	datePicker           *datePickerDemo
	descriptions         *descriptionsDemo
	editableTabs         *editableTabsDemo
	empty                *emptyDemo
	expandableText       *expandableTextDemo
	imagePreview         *imagePreviewDemo
	imageView            *imageViewDemo
	indicator            *indicatorDemo
	inputGroup           *inputGroupDemo
	inputGroupOverviews  map[string]*inputGroupDemo
	inputNumber          *inputNumberDemo
	inputOTP             *inputOTPDemo
	inputTag             *inputTagDemo
	mentions             *mentionsDemo
	message              *messageDemo
	messageScroller      *messageScrollerDemo
	overflowList         *overflowListDemo
	pagerBound           bool
	pager                *pagination.State
	popconfirm           *popconfirmDemo
	questionnaire        *questionnaireDemo
	rate                 *rateDemo
	resizable            *resizableDemo
	result               *resultDemo
	scrollArea           *scrollAreaDemo
	selectGroups         *selectGroupsDemo
	skeleton             *skeletonDemo
	sliderMarks          *sliderMarksDemo
	statistic            *statisticDemo
	steps                *stepsDemo
	table                map[string]*tableDemo
	tag                  *tagDemo
	timePicker           *timePickerDemo
	timeline             *timelineDemo
	toggleGroup          []*toggleGroupDemo
	tour                 *tourDemo
	transfer             *transferDemo
	tree                 *treeDemo
	treeNavigation       *treeNavigationDemo
	upload               *uploadDemo
}

func (s *State) models() *exampleModels {
	if s.example == nil {
		s.example = new(exampleModels)
	}
	return s.example
}

// Close ends the lifetimes of the pages embedded in this example.
func (s *State) Close() {
	if s.page != nil {
		s.page.Close()
	}
	if s.list != nil && s.list.page != nil {
		s.list.page.Close()
	}
}
