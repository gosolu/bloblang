// Copyright 2026 Redpanda Data, Inc.

package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	envRegex        = regexp.MustCompile(`\${[0-9A-Za-z_.]+(:((\${[^}]+})|[^}])*)?(?:\|[0-9A-Za-z]+)?}`)
	escapedEnvRegex = regexp.MustCompile(`\${({[0-9A-Za-z_.]+(:((\${[^}]+})|[^}])*)?})}`)
)

var lineBreakReplacer = strings.NewReplacer(
	"\n", `\n`,
	"\r", `\r`,
	"\u0085", `\N`,
	"\u2028", `\L`,
	"\u2029", `\P`,
)

type errMissingEnvVars struct {
	Variables   []string
	BestAttempt []byte
}

func (e *errMissingEnvVars) Error() string {
	return fmt.Sprintf("required environment variables were not set: %v", e.Variables)
}

func replaceEnvVariables(ctx context.Context, inBytes []byte, envLookupFunc func(context.Context, string) (string, bool)) (replaced []byte, err error) {
	var missingVarsErr errMissingEnvVars

	var errs []error
	replaced = envRegex.ReplaceAllFunc(inBytes, func(content []byte) []byte {
		var value string
		var ok bool
		if len(content) > 3 {
			var name, funcName string
			if colonIndex := bytes.IndexByte(content, ':'); colonIndex == -1 {
				envVarSpecifier := content[2 : len(content)-1]

				varName := envVarSpecifier
				if pipeIndex := bytes.LastIndex(envVarSpecifier, []byte{'|'}); pipeIndex != -1 {
					varName = envVarSpecifier[:pipeIndex]
					funcName = string(envVarSpecifier[pipeIndex+1:])
				}

				name = string(varName)
				if value, ok = envLookupFunc(ctx, name); !ok {
					missingVarsErr.Variables = append(missingVarsErr.Variables, string(varName))
				}
			} else {
				varName := content[2:colonIndex]
				remaining := content[colonIndex+1 : len(content)-1]
				defaultVal := remaining
				if pipeIndex := bytes.LastIndex(remaining, []byte{'|'}); pipeIndex != -1 {
					defaultVal = remaining[:pipeIndex]
					funcName = string(remaining[pipeIndex+1:])
				}

				name = string(varName)
				value, _ = envLookupFunc(ctx, name)
				if value == "" {
					value = string(defaultVal)
				}
			}

			var err error
			switch funcName {
			case "base64decode":
				var decoded []byte
				if decoded, err = base64.StdEncoding.DecodeString(value); err != nil {
					err = fmt.Errorf("failed to decode base64-encoded env var: %s", err)
				} else {
					value = string(decoded)
				}
			default:
				if funcName != "" {
					err = fmt.Errorf("unknown env var decode function: %s", funcName)
				}
			}
			if err == nil && !utf8.ValidString(value) {
				err = fmt.Errorf("value of env var %s is not valid UTF-8", name)
			}
			if err != nil {
				errs = append(errs, err)
			}

			value = lineBreakReplacer.Replace(strings.TrimRight(value, "\r"))
		}
		return []byte(value)
	})
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	replaced = escapedEnvRegex.ReplaceAll(replaced, []byte("$$$1"))

	if len(missingVarsErr.Variables) > 0 {
		missingVarsErr.BestAttempt = replaced
		err = &missingVarsErr
		replaced = nil
	}
	return
}
