package strip

// QuestionOption is one multiple-choice option on a question card.
type QuestionOption struct {
	Label       string
	Description string
}

// QuestionItem is one structured prompt shown by the question overlay.
type QuestionItem struct {
	Header      string
	Question    string
	Options     []QuestionOption
	MultiSelect bool
}

// QuestionAnswer is the user's answer to one QuestionItem.
type QuestionAnswer struct {
	// Selected are chosen option labels (empty when only Other text was used).
	Selected []string
	// Other is free-text when the user picked Other or typed notes.
	Other string
}
