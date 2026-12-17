package testastic

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/goccy/go-yaml/lexer"
	"github.com/goccy/go-yaml/token"
)

type expectedYAML struct {
	Documents yamlDocuments
	Raw       string
}

const yamlMatcherPlaceholderPrefix = "__TESTASTIC_YAML_MATCHER_"

type yamlMatcherPreparer struct{}

func (yamlMatcherPreparer) prepare(source string, opts matcherCompileOptions) (preparedMatcherSource, error) {
	openDelim, closeDelim := opts.delimiters()

	sites := matcherSourceSites(
		source,
		matcherSourceRules{
			unclosedBacktickConsumes: true,
			openDelim:                openDelim,
			closeDelim:               closeDelim,
		},
		rawMatcherPlaceholder,
	)
	if len(sites) == 0 {
		return preparedMatcherSource{source: source}, nil
	}

	decodeDoubleQuotedYAMLSites(source, sites)

	literalSource := substituteMatcherSourceSites(source, sites, "null")

	documents, err := parseYAMLDocuments([]byte(literalSource))
	if err != nil {
		return preparedMatcherSource{}, err
	}

	literalValues := make(map[string]struct{})
	for _, document := range documents {
		collectStringValues(document, literalValues)
	}

	return preparedMatcherSource{
		source:      source,
		sites:       sites,
		placeholder: yamlMatcherPlaceholderPrefix,
		collides: func(candidate string) bool {
			return containsAnyStringValue(literalValues, candidate)
		},
		embedded: true,
	}, nil
}

func decodeDoubleQuotedYAMLSites(source string, sites []matcherSourceSite) {
	probes := make([]string, len(sites))
	nextProbe := 0

	var probed strings.Builder

	lastEnd := 0

	for index, site := range sites {
		probe, next := allocateMatcherPlaceholder("__TESTASTIC_YAML_PROBE_", nextProbe, func(candidate string) bool {
			return strings.Contains(source, candidate)
		})
		nextProbe = next
		probes[index] = probe

		probed.WriteString(source[lastEnd:site.start])
		probed.WriteString(probe)

		lastEnd = site.end
	}

	probed.WriteString(source[lastEnd:])

	doubleQuoted := make(map[string]struct{})

	for _, tok := range lexer.Tokenize(probed.String()) {
		if tok.Type != token.DoubleQuoteType {
			continue
		}

		for _, probe := range probes {
			if strings.Contains(tok.Value, probe) {
				doubleQuoted[probe] = struct{}{}
			}
		}
	}

	for index := range sites {
		if _, ok := doubleQuoted[probes[index]]; ok {
			sites[index].original = decodeJSONStringLiteral(sites[index].original)
			sites[index].expression = decodeJSONStringLiteral(sites[index].expression)
		}
	}
}

// parseExpectedYAMLFile reads and parses an expected YAML file, replacing template expressions with matchers.
func parseExpectedYAMLFile(path string, opts matcherCompileOptions) (*expectedYAML, error) {
	content, err := os.ReadFile(path) //nolint:gosec // Path is controlled by test code.
	if err != nil {
		return nil, fmt.Errorf("failed to read expected YAML file: %w", err)
	}

	return parseExpectedYAMLString(string(content), opts)
}

func parseExpectedYAMLString(content string, opts matcherCompileOptions) (*expectedYAML, error) {
	program, err := compileMatcherProgram(content, yamlMatcherPreparer{}, opts)
	if err != nil {
		compileErr, ok := errors.AsType[*matcherCompileError](err)
		if ok {
			return nil, fmt.Errorf("failed to parse matcher %q: %w", compileErr.expression, compileErr.cause)
		}

		return nil, fmt.Errorf("failed to parse expected YAML: %w", err)
	}

	expected := &expectedYAML{Raw: program.original}

	documents, err := parseYAMLDocuments([]byte(program.sourceForParser()))
	if err != nil {
		return nil, fmt.Errorf("failed to parse expected YAML: %w", err)
	}

	for index, document := range documents {
		replaced, resolveErr := program.resolve(document)
		if resolveErr != nil {
			return nil, resolveErr
		}

		documents[index] = replaced
	}

	expected.Documents = documents

	return expected, nil
}
