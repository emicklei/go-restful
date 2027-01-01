package restful

// Copyright 2013 Ernest Micklei. All rights reserved.
// Use of this source code is governed by a license
// that can be found in the LICENSE file.

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"sync"
)

// regexpCache shares validated matchers keyed by regular expression string.
// Plain path templates do not keep a compiled regexp until a regex router uses it.
var regexpCache sync.Map

type pathMatcher struct {
	expression string
	once       sync.Once
	compiled   *regexp.Regexp
}

func (m *pathMatcher) regexp() *regexp.Regexp {
	m.once.Do(func() {
		if m.compiled == nil {
			// The same expression was successfully compiled during registration.
			m.compiled = regexp.MustCompile(m.expression)
		}
	})
	return m.compiled
}

func (m *pathMatcher) FindStringSubmatch(s string) []string {
	return m.regexp().FindStringSubmatch(s)
}

func (m *pathMatcher) MatchString(s string) bool {
	return m.regexp().MatchString(s)
}

// PathExpression holds the path details needed to match HTTP requests.
type pathExpression struct {
	LiteralCount int      // the number of literal characters (means those not resulting from template variable substitution)
	VarNames     []string // the names of parameters (enclosed by {}) in the path
	VarCount     int      // the number of named parameters (enclosed by {}) in the path
	Matcher      *pathMatcher
	Source       string // Path as defined by the RouteBuilder
	tokens       []string
}

// NewPathExpression creates a PathExpression from the input URL path.
// Returns an error if the path is invalid.
func newPathExpression(path string) (*pathExpression, error) {
	expression, literalCount, varNames, varCount, tokens := templateToRegularExpression(path)
	eager := false
	for _, token := range tokens {
		if strings.HasPrefix(token, "{") {
			if colon := strings.Index(token, ":"); colon != -1 && strings.TrimSpace(token[colon+1:len(token)-1]) != "*" {
				eager = true
				break
			}
		}
	}
	cached, ok := regexpCache.Load(expression)
	if !ok {
		compiled, err := regexp.Compile(expression)
		if err != nil {
			return nil, err
		}
		matcher := &pathMatcher{expression: expression}
		if eager {
			matcher.compiled = compiled
		}
		cached, _ = regexpCache.LoadOrStore(expression, matcher)
	}
	matcher := cached.(*pathMatcher)
	if eager {
		// Custom and ordinary templates can generate the same regexp string.
		matcher.regexp()
	}
	return &pathExpression{literalCount, varNames, varCount, matcher, expression, tokens}, nil
}

// http://jsr311.java.net/nonav/releases/1.1/spec/spec3.html#x3-370003.7.3
func templateToRegularExpression(template string) (expression string, literalCount int, varNames []string, varCount int, tokens []string) {
	var buffer bytes.Buffer
	buffer.WriteString("^")
	//tokens = strings.Split(template, "/")
	tokens = tokenizePath(template)
	for _, each := range tokens {
		if each == "" {
			continue
		}
		buffer.WriteString("/")
		if strings.HasPrefix(each, "{") {
			// check for regular expression in variable
			colon := strings.Index(each, ":")
			var varName string
			if colon != -1 {
				// extract expression
				varName = strings.TrimSpace(each[1:colon])
				paramExpr := strings.TrimSpace(each[colon+1 : len(each)-1])
				if paramExpr == "*" { // special case
					buffer.WriteString("(.*)")
				} else {
					buffer.WriteString(fmt.Sprintf("(%s)", paramExpr)) // between colon and closing moustache
				}
			} else {
				// plain var
				varName = strings.TrimSpace(each[1 : len(each)-1])
				buffer.WriteString("([^/]+?)")
			}
			varNames = append(varNames, varName)
			varCount += 1
		} else {
			literalCount += len(each)
			encoded := each // TODO URI encode
			buffer.WriteString(regexp.QuoteMeta(encoded))
		}
	}
	return strings.TrimRight(buffer.String(), "/") + "(/.*)?$", literalCount, varNames, varCount, tokens
}
