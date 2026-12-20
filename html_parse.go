package testastic

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

type htmlNodeType string

const (
	htmlElement htmlNodeType = "element"
	htmlText    htmlNodeType = "text"
	htmlComment htmlNodeType = "comment"
	htmlDoctype htmlNodeType = "doctype"
)

// htmlNode represents a normalized HTML node for comparison.
type htmlNode struct {
	Type       htmlNodeType
	Tag        string
	Attributes map[string]any
	Children   []*htmlNode
	Text       any
	Path       string
}

type expectedHTML struct {
	Root *htmlNode
	Raw  string
}

const (
	htmlMatcherPlaceholderPrefix = "__TESTASTIC_HTML_MATCHER_"
	htmlMatcherProbePrefix       = "__TESTASTIC_HTML_PROBE_"
	htmlEncodedApostrophe        = "&#39;"
	htmlEncodedApostropheSuffix  = "#39;"
	htmlNamespaceSVG             = "svg"
	htmlNamespaceMath            = "math"

	// htmlDocumentTag is the synthetic tag for the document root node.
	htmlDocumentTag = "#document"
)

var (
	htmlEncodedApostropheRunRe = regexp.MustCompile(`&(?:amp;)*#39;`)
	htmlEscapedApostropheRunRe = regexp.MustCompile(`&amp;((?:amp;)*#39;)`)
)

type htmlForeignFrame struct {
	namespace string
	tag       string
	htmlInt   bool
	mathText  bool
}

type htmlMatcherPreparer struct {
	fragmentContext string
}

type htmlParseContext struct {
	program            *matcherProgram
	preserveWhitespace bool
}

func (p htmlMatcherPreparer) prepare(source string, opts matcherCompileOptions) (preparedMatcherSource, error) {
	values, err := parseHTMLValues(source, p.fragmentContext)
	if err != nil {
		return preparedMatcherSource{}, fmt.Errorf("parse HTML literals: %w", err)
	}

	openDelim, closeDelim := opts.delimiters()

	sites := matcherSourceSites(
		source,
		matcherSourceRules{openDelim: openDelim, closeDelim: closeDelim},
		rawMatcherPlaceholder,
	)
	decodeSingleQuotedHTMLAttributeSites(source, sites, openDelim, closeDelim, p.fragmentContext)

	return preparedMatcherSource{
		source:           source,
		sites:            sites,
		placeholder:      htmlMatcherPlaceholderPrefix,
		collides:         func(candidate string) bool { return containsHTMLValue(values, candidate) },
		embedded:         true,
		trimWholeMatcher: true,
	}, nil
}

func encodeSingleQuotedHTMLMatcher(text string) string {
	escaped := htmlEncodedApostropheRunRe.ReplaceAllStringFunc(text, func(match string) string {
		return "&amp;" + match[1:]
	})

	return strings.ReplaceAll(escaped, "'", htmlEncodedApostrophe)
}

func decodeSingleQuotedHTMLMatcher(text string) string {
	decoded := strings.ReplaceAll(text, htmlEncodedApostrophe, "'")

	return htmlEscapedApostropheRunRe.ReplaceAllString(decoded, "&$1")
}

func decodeSingleQuotedHTMLAttributeSites(
	source string, sites []matcherSourceSite, openDelim, closeDelim, fragmentContext string,
) {
	if !anyHTMLSiteContains(sites, htmlEncodedApostropheSuffix) {
		return
	}

	probed, probes := buildHTMLMatcherProbeSource(source, sites)
	singleQuoted := classifySingleQuotedHTMLAttributeProbes(probed, probes, fragmentContext)

	for index := range sites {
		if !singleQuoted[probes[index]] {
			continue
		}

		rawOriginal := sites[index].original
		rawBody := rawOriginal[len(openDelim) : len(rawOriginal)-len(closeDelim)]
		decodedBody := decodeSingleQuotedHTMLMatcher(rawBody)
		sites[index].original = openDelim + decodedBody + closeDelim
		sites[index].expression = strings.Trim(decodedBody, " \t")
	}
}

func anyHTMLSiteContains(sites []matcherSourceSite, substr string) bool {
	for _, site := range sites {
		if strings.Contains(site.original, substr) {
			return true
		}
	}

	return false
}

func buildHTMLMatcherProbeSource(source string, sites []matcherSourceSite) (string, []string) {
	probes := make([]string, len(sites))
	nextProbe := 0

	var probed strings.Builder

	lastEnd := 0

	for index, site := range sites {
		probe, next := allocateMatcherPlaceholder(htmlMatcherProbePrefix, nextProbe, func(candidate string) bool {
			return strings.Contains(source, candidate)
		})
		nextProbe = next
		probes[index] = probe

		probed.WriteString(source[lastEnd:site.start])
		probed.WriteString(probe)

		lastEnd = site.end
	}

	probed.WriteString(source[lastEnd:])

	return probed.String(), probes
}

func classifySingleQuotedHTMLAttributeProbes(
	probed string, probes []string, fragmentContext string,
) map[string]bool {
	singleQuoted := make(map[string]bool, len(probes))

	var tokenizer *html.Tokenizer
	if fragmentContext != "" {
		tokenizer = html.NewTokenizerFragment(strings.NewReader(probed), fragmentContext)
	} else {
		tokenizer = html.NewTokenizer(strings.NewReader(probed))
	}

	var stack []htmlForeignFrame

	for {
		tokenizer.AllowCDATA(len(stack) > 0 && stack[len(stack)-1].namespace != "")

		tt := tokenizer.Next()
		if tt == html.ErrorToken {
			return singleQuoted
		}

		switch tt { //nolint:exhaustive // Only tag tokens carry attributes or update foreign-content scope.
		case html.StartTagToken, html.SelfClosingTagToken:
			raw := string(tokenizer.Raw())
			tok := tokenizer.Token()

			scanSingleQuotedHTMLAttributeProbes(raw, probes, singleQuoted)

			stack = advanceHTMLForeignStackStart(stack, tt, tok, tokenizer)
		case html.EndTagToken:
			tok := tokenizer.Token()
			stack = advanceHTMLForeignStackEnd(stack, tok.Data)
		}
	}
}

func advanceHTMLForeignStackStart(
	stack []htmlForeignFrame, tt html.TokenType, tok html.Token, tokenizer *html.Tokenizer,
) []htmlForeignFrame {
	if isInForeignContentForStartTag(stack, tok.Data) {
		if !isHTMLForeignBreakout(tok) {
			tokenizer.NextIsNotRawText()

			if tt == html.StartTagToken {
				ns := stack[len(stack)-1].namespace
				stack = append(stack, htmlForeignFrame{
					namespace: ns,
					tag:       tok.Data,
					htmlInt:   isForeignHTMLIntegrationPoint(ns, tok),
					mathText:  isMathMLTextIntegrationPoint(ns, tok.Data),
				})
			}

			return stack
		}

		stack = popForeignBreakoutScope(stack)
	}

	if tt != html.StartTagToken {
		return stack
	}

	if tok.Data == htmlNamespaceSVG || tok.Data == htmlNamespaceMath {
		return append(stack, htmlForeignFrame{namespace: tok.Data, tag: tok.Data})
	}

	if len(stack) > 0 && !isVoidElement(tok.Data) {
		return append(stack, htmlForeignFrame{tag: tok.Data})
	}

	return stack
}

func advanceHTMLForeignStackEnd(stack []htmlForeignFrame, tag string) []htmlForeignFrame {
	for i, frame := range slices.Backward(stack) {
		if strings.EqualFold(frame.tag, tag) {
			return stack[:i]
		}
	}

	return stack
}

func isInForeignContentForStartTag(stack []htmlForeignFrame, tag string) bool {
	if len(stack) == 0 {
		return false
	}

	top := stack[len(stack)-1]
	if top.namespace == "" || top.htmlInt {
		return false
	}

	if top.mathText && tag != "mglyph" && tag != "malignmark" {
		return false
	}

	if top.namespace == htmlNamespaceMath && top.tag == "annotation-xml" && tag == htmlNamespaceSVG {
		return false
	}

	return true
}

func popForeignBreakoutScope(stack []htmlForeignFrame) []htmlForeignFrame {
	for i, frame := range slices.Backward(stack) {
		if frame.namespace == "" || frame.htmlInt || frame.mathText {
			return stack[:i+1]
		}
	}

	return stack[:0]
}

func isForeignHTMLIntegrationPoint(namespace string, tok html.Token) bool {
	switch namespace {
	case htmlNamespaceSVG:
		switch tok.Data {
		case "desc", "foreignobject", "title":
			return true
		}
	case htmlNamespaceMath:
		if tok.Data != "annotation-xml" {
			return false
		}

		for _, attr := range tok.Attr {
			if attr.Key == "encoding" &&
				(strings.EqualFold(attr.Val, "text/html") ||
					strings.EqualFold(attr.Val, "application/xhtml+xml")) {
				return true
			}
		}
	}

	return false
}

func isMathMLTextIntegrationPoint(namespace, tag string) bool {
	if namespace != htmlNamespaceMath {
		return false
	}

	switch tag {
	case "mi", "mo", "mn", "ms", "mtext":
		return true
	default:
		return false
	}
}

func isHTMLForeignBreakout(tok html.Token) bool {
	if tok.Data == "font" {
		for _, attr := range tok.Attr {
			if attr.Key == "color" || attr.Key == "face" || attr.Key == "size" {
				return true
			}
		}

		return false
	}

	switch tok.Data {
	case "b", "big", "blockquote", "body", "br", "center", "code", "dd", "div", "dl", "dt",
		"em", "embed", "h1", "h2", "h3", "h4", "h5", "h6", "head", "hr", "i", "img", "li",
		"listing", "menu", "meta", "nobr", "ol", "p", "pre", "ruby", "s", "small", "span",
		"strong", "strike", "sub", "sup", "table", "tt", "u", "ul", "var":
		return true
	default:
		return false
	}
}

func scanSingleQuotedHTMLAttributeProbes(raw string, probes []string, singleQuoted map[string]bool) {
	index := skipHTMLTagName(raw)

	for index < len(raw) {
		index = skipHTMLAttrSeparators(raw, index)
		if index >= len(raw) || raw[index] == '>' {
			return
		}

		index = skipHTMLAttrName(raw, index)
		index = skipHTMLSpaces(raw, index)

		if index >= len(raw) || raw[index] != '=' {
			continue
		}

		index = skipHTMLSpaces(raw, index+1)
		if index >= len(raw) {
			return
		}

		quote := raw[index]
		if quote != '\'' && quote != '"' {
			index = skipUnquotedHTMLAttrValue(raw, index)

			continue
		}

		val, nextIndex := readQuotedHTMLAttrValue(raw, index, quote)
		if quote == '\'' {
			markContainedHTMLProbes(val, probes, singleQuoted)
		}

		index = nextIndex
	}
}

func skipHTMLTagName(raw string) int {
	index := 1
	for index < len(raw) && !isHTMLAttrSpace(raw[index]) && raw[index] != '/' && raw[index] != '>' {
		index++
	}

	return index
}

func skipHTMLAttrSeparators(raw string, index int) int {
	for index < len(raw) && (isHTMLAttrSpace(raw[index]) || raw[index] == '/') {
		index++
	}

	return index
}

func skipHTMLSpaces(raw string, index int) int {
	for index < len(raw) && isHTMLAttrSpace(raw[index]) {
		index++
	}

	return index
}

func skipHTMLAttrName(raw string, index int) int {
	nameStart := index

	for index < len(raw) && !isHTMLAttrSpace(raw[index]) && raw[index] != '/' && raw[index] != '>' {
		if raw[index] == '=' && index > nameStart {
			break
		}

		index++
	}

	return index
}

func skipUnquotedHTMLAttrValue(raw string, index int) int {
	for index < len(raw) && !isHTMLAttrSpace(raw[index]) && raw[index] != '>' {
		index++
	}

	return index
}

func readQuotedHTMLAttrValue(raw string, quoteIndex int, quote byte) (string, int) {
	valStart := quoteIndex + 1
	index := valStart

	for index < len(raw) && raw[index] != quote {
		index++
	}

	val := raw[valStart:index]
	if index < len(raw) {
		index++
	}

	return val, index
}

func markContainedHTMLProbes(val string, probes []string, matched map[string]bool) {
	for _, probe := range probes {
		if strings.Contains(val, probe) {
			matched[probe] = true
		}
	}
}

func isHTMLAttrSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\f' || b == '\r'
}

// parseExpectedHTMLFile reads and parses an expected HTML file, replacing template expressions with matchers.
func parseExpectedHTMLFile(
	path string, opts matcherCompileOptions, preserveWhitespace bool, fragmentContext string,
) (*expectedHTML, error) {
	content, err := os.ReadFile(path) //nolint:gosec // Path is controlled by test code.
	if err != nil {
		return nil, fmt.Errorf("failed to read expected HTML file: %w", err)
	}

	expected, err := parseExpectedHTMLString(string(content), opts, preserveWhitespace, fragmentContext)
	if err != nil {
		_, isCompileError := errors.AsType[*matcherCompileError](err)
		if !isCompileError {
			return nil, err
		}

		if errors.Is(err, errUnknownMatcher) {
			return nil, fmt.Errorf(
				"failed to parse expected HTML file %s: %w, register custom matchers with WithMatcher",
				path,
				err,
			)
		}

		return nil, fmt.Errorf("failed to parse expected HTML file %s: %w", path, err)
	}

	return expected, nil
}

func parseExpectedHTMLString(
	content string, opts matcherCompileOptions, preserveWhitespace bool, fragmentContext string,
) (*expectedHTML, error) {
	program, err := compileMatcherProgram(content, htmlMatcherPreparer{fragmentContext: fragmentContext}, opts)
	if err != nil {
		_, isCompileError := errors.AsType[*matcherCompileError](err)
		if !isCompileError {
			return nil, fmt.Errorf("failed to parse expected HTML: %w", err)
		}

		return nil, err
	}

	ctx := htmlParseContext{
		program:            &program,
		preserveWhitespace: preserveWhitespace,
	}

	root, err := parseHTMLNodeTree(program.sourceForParser(), ctx, fragmentContext, "failed to parse expected HTML")
	if err != nil {
		return nil, err
	}

	return &expectedHTML{Root: root, Raw: program.original}, nil
}

func parseHTMLNodeTree(
	source string, ctx htmlParseContext, fragmentContext, errPrefix string,
) (*htmlNode, error) {
	if fragmentContext != "" {
		nodes, err := html.ParseFragment(strings.NewReader(source), htmlFragmentContextNode(fragmentContext))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", errPrefix, err)
		}

		return convertFragmentTohtmlNode(nodes, ctx)
	}

	doc, err := html.Parse(strings.NewReader(source))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", errPrefix, err)
	}

	return convertTohtmlNode(doc, ctx, "")
}

func htmlFragmentContextNode(tag string) *html.Node {
	return &html.Node{
		Type:     html.ElementNode,
		DataAtom: atom.Lookup([]byte(tag)),
		Data:     tag,
	}
}

func parseHTMLValues(content, fragmentContext string) ([]string, error) {
	var values []string

	var collect func(*html.Node)

	collect = func(node *html.Node) {
		values = append(values, node.Data)

		for _, attr := range node.Attr {
			values = append(values, attr.Val)
		}

		for child := node.FirstChild; child != nil; child = child.NextSibling {
			collect(child)
		}
	}

	if fragmentContext != "" {
		nodes, err := html.ParseFragment(strings.NewReader(content), htmlFragmentContextNode(fragmentContext))
		if err != nil {
			return nil, fmt.Errorf("parse HTML values: %w", err)
		}

		for _, node := range nodes {
			collect(node)
		}

		return values, nil
	}

	doc, err := html.Parse(strings.NewReader(content))
	if err != nil {
		return nil, fmt.Errorf("parse HTML values: %w", err)
	}

	collect(doc)

	return values, nil
}

func containsHTMLValue(values []string, candidate string) bool {
	for _, value := range values {
		if strings.Contains(value, candidate) {
			return true
		}
	}

	return false
}

func parseActualHTMLBytes(data []byte, fragmentContext string) (*htmlNode, error) {
	return parseHTMLNodeTree(string(data), htmlParseContext{}, fragmentContext, "failed to parse actual HTML")
}

func convertFragmentTohtmlNode(nodes []*html.Node, ctx htmlParseContext) (*htmlNode, error) {
	root := &htmlNode{
		Type: htmlElement,
		Tag:  htmlDocumentTag,
		Path: "",
	}

	childCounts := make(map[string]int)
	for _, node := range nodes {
		childNode, err := convertChildTohtmlNode(node, ctx, "", childCounts)
		if err != nil {
			return nil, err
		}

		if childNode != nil {
			root.Children = append(root.Children, childNode)
		}
	}

	return root, nil
}

// convertTohtmlNode converts an html.Node to an htmlNode tree.
//
//nolint:nilnil // DOM conversion ignores unsupported node types with a nil node.
func convertTohtmlNode(n *html.Node, ctx htmlParseContext, parentPath string) (*htmlNode, error) {
	if n == nil {
		return nil, nil
	}

	switch n.Type { //nolint:exhaustive // Only handling relevant node types.
	case html.ElementNode:
		return convertElementTohtmlNode(n, ctx, buildElementPath(parentPath, n.Data))

	case html.TextNode:
		text := n.Data

		resolved, err := resolveHTMLTextValue(text, ctx)
		if err != nil {
			return nil, err
		}

		return &htmlNode{
			Type: htmlText,
			Text: resolved,
			Path: parentPath + " (text)",
		}, nil

	case html.CommentNode:
		resolved, err := resolveHTMLValue(n.Data, ctx.program)
		if err != nil {
			return nil, err
		}

		return &htmlNode{
			Type: htmlComment,
			Text: resolved,
			Path: parentPath + " (comment)",
		}, nil

	case html.DoctypeNode:
		return &htmlNode{
			Type: htmlDoctype,
			Tag:  n.Data,
			Path: "<!DOCTYPE>",
		}, nil

	case html.DocumentNode:
		return convertDocumentTohtmlNode(n, ctx)

	default:
		return nil, nil
	}
}

func convertElementTohtmlNode(n *html.Node, ctx htmlParseContext, path string) (*htmlNode, error) {
	node := &htmlNode{
		Type:       htmlElement,
		Tag:        n.Data,
		Path:       path,
		Attributes: make(map[string]any, len(n.Attr)),
	}

	for _, attr := range n.Attr {
		resolved, err := resolveHTMLValue(attr.Val, ctx.program)
		if err != nil {
			return nil, err
		}

		node.Attributes[htmlAttrKey(attr)] = resolved
	}

	childCounts := make(map[string]int)
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		child, err := convertChildTohtmlNode(c, ctx, path, childCounts)
		if err != nil {
			return nil, err
		}

		if child != nil {
			node.Children = append(node.Children, child)
		}
	}

	return node, nil
}

func htmlAttrKey(attr html.Attribute) string {
	if attr.Namespace != "" {
		return attr.Namespace + ":" + attr.Key
	}

	return attr.Key
}

func convertDocumentTohtmlNode(n *html.Node, ctx htmlParseContext) (*htmlNode, error) {
	var firstElement *html.Node

	needsWrapper := false

	for c := n.FirstChild; c != nil; c = c.NextSibling {
		switch c.Type { //nolint:exhaustive // Only doctype, comment, and element children affect document wrapping.
		case html.DoctypeNode, html.CommentNode:
			needsWrapper = true
		case html.ElementNode:
			if firstElement == nil {
				firstElement = c
			}
		}
	}

	if !needsWrapper && firstElement != nil {
		return convertTohtmlNode(firstElement, ctx, "")
	}

	root := &htmlNode{
		Type: htmlElement,
		Tag:  htmlDocumentTag,
		Path: "",
	}

	for child := n.FirstChild; child != nil; child = child.NextSibling {
		childNode, err := convertTohtmlNode(child, ctx, "")
		if err != nil {
			return nil, err
		}

		if childNode != nil {
			root.Children = append(root.Children, childNode)
		}
	}

	return root, nil
}

// convertChildTohtmlNode handles child node conversion with proper path indexing.
//
//nolint:nilnil // DOM conversion ignores child node types with a nil node.
func convertChildTohtmlNode(
	n *html.Node, ctx htmlParseContext, parentPath string, childCounts map[string]int,
) (*htmlNode, error) {
	if n == nil {
		return nil, nil
	}

	if n.Type == html.ElementNode {
		tag := n.Data
		index := childCounts[tag]
		childCounts[tag]++

		return convertElementTohtmlNode(n, ctx, buildElementPathWithIndex(parentPath, tag, index))
	}

	return convertTohtmlNode(n, ctx, parentPath)
}

func buildElementPath(parentPath, tag string) string {
	if parentPath == "" {
		return tag
	}

	return parentPath + " > " + tag
}

// buildElementPathWithIndex builds an HTML path with index for repeated elements.
func buildElementPathWithIndex(parentPath, tag string, index int) string {
	if parentPath == "" {
		if index == 0 {
			return tag
		}

		return fmt.Sprintf("%s[%d]", tag, index)
	}

	if index == 0 {
		return parentPath + " > " + tag
	}

	return fmt.Sprintf("%s > %s[%d]", parentPath, tag, index)
}

func resolveHTMLTextValue(value string, ctx htmlParseContext) (any, error) {
	if ctx.program == nil {
		return value, nil
	}

	if ctx.preserveWhitespace {
		return ctx.program.resolveStringExact(value)
	}

	return ctx.program.resolve(value)
}

func resolveHTMLValue(value string, program *matcherProgram) (any, error) {
	if program == nil {
		return value, nil
	}

	return program.resolve(value)
}
