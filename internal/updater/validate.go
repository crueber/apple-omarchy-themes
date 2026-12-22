package updater

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// ExpectedBundleID is the required CFBundleIdentifier for Omarchy Themes for Mac.
const ExpectedBundleID = "us.packden.omarchy-themes-for-mac"

const (
	maxPlistSize    = 1 << 20 // 1 MiB
	codesignTimeout = 30 * time.Second
)

// ValidateAppBundle checks that bundlePath is a well-formed .app bundle with
// the expected bundle identifier, a valid executable, and (on macOS) a valid
// code signature unless originalBundlePath also fails verification (local dev build).
func ValidateAppBundle(bundlePath, originalBundlePath string) error {
	if strings.TrimSpace(bundlePath) == "" {
		return errors.New("bundle path is empty")
	}
	if !strings.HasSuffix(filepath.Base(bundlePath), ".app") {
		return fmt.Errorf("bundle path %q does not end with .app", bundlePath)
	}
	info, err := os.Stat(bundlePath)
	if err != nil {
		return fmt.Errorf("stat bundle %q: %w", bundlePath, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("bundle path %q is not a directory", bundlePath)
	}

	plistPath := filepath.Join(bundlePath, "Contents", "Info.plist")
	plistData, err := readFileLimited(plistPath, maxPlistSize)
	if err != nil {
		return fmt.Errorf("read Info.plist: %w", err)
	}

	bundleID, execName, err := parseInfoPlist(plistData)
	if err != nil {
		return fmt.Errorf("parse Info.plist: %w", err)
	}

	if bundleID != ExpectedBundleID {
		return fmt.Errorf("unexpected CFBundleIdentifier %q (expected %q)", bundleID, ExpectedBundleID)
	}
	if execName == "" {
		return errors.New("missing CFBundleExecutable in Info.plist")
	}
	if execName == "." || execName == ".." || strings.ContainsAny(execName, `/\`) {
		return fmt.Errorf("invalid CFBundleExecutable %q", execName)
	}

	execPath := filepath.Join(bundlePath, "Contents", "MacOS", execName)
	execInfo, err := os.Lstat(execPath)
	if err != nil {
		return fmt.Errorf("stat bundle executable %q: %w", execPath, err)
	}
	if !execInfo.Mode().IsRegular() {
		return fmt.Errorf("bundle executable %q is not a regular file", execName)
	}
	if execInfo.Size() == 0 {
		return fmt.Errorf("bundle executable %q is empty", execName)
	}
	if execInfo.Mode().Perm()&0o111 == 0 {
		return fmt.Errorf("bundle executable %q is not executable", execName)
	}

	if runtime.GOOS == "darwin" {
		// Best-effort removal of quarantine attribute before verification.
		_ = exec.Command("xattr", "-dr", "com.apple.quarantine", bundlePath).Run()

		if sigErr := verifyCodeSignature(bundlePath); sigErr != nil {
			if originalBundlePath != "" && verifyCodeSignature(originalBundlePath) != nil {
				return nil
			}
			return fmt.Errorf("code signature verification failed: %w", sigErr)
		}
	}

	return nil
}

func verifyCodeSignature(bundlePath string) error {
	ctx, cancel := context.WithTimeout(context.Background(), codesignTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "codesign", "--verify", "--deep", "--strict", bundlePath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("%w: %s", err, msg)
		}
		return err
	}
	return nil
}

func readFileLimited(path string, maxBytes int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("file exceeds %d byte limit", maxBytes)
	}
	return data, nil
}

// parseInfoPlist strictly parses an XML plist and returns top-level
// CFBundleIdentifier and CFBundleExecutable string values.
func parseInfoPlist(data []byte) (bundleID, execName string, err error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true

	var sawPlist bool
	for {
		tok, tokErr := dec.Token()
		if tokErr == io.EOF {
			break
		}
		if tokErr != nil {
			return "", "", fmt.Errorf("invalid XML: %w", tokErr)
		}

		switch t := tok.(type) {
		case xml.StartElement:
			if sawPlist {
				return "", "", fmt.Errorf("unexpected trailing element <%s>", t.Name.Local)
			}
			if t.Name.Local != "plist" {
				return "", "", fmt.Errorf("expected root <plist>, got <%s>", t.Name.Local)
			}
			sawPlist = true
			bundleID, execName, err = parsePlistRoot(dec)
			if err != nil {
				return "", "", err
			}
		case xml.CharData:
			if len(bytes.TrimSpace(t)) != 0 {
				return "", "", errors.New("unexpected text outside <plist>")
			}
		case xml.ProcInst, xml.Comment, xml.Directive:
			continue
		}
	}

	if !sawPlist {
		return "", "", errors.New("missing root <plist> element")
	}
	return bundleID, execName, nil
}

func parsePlistRoot(dec *xml.Decoder) (bundleID, execName string, err error) {
	sawDict := false
	for {
		tok, tokErr := dec.Token()
		if tokErr == io.EOF {
			return "", "", errors.New("unclosed <plist> element")
		}
		if tokErr != nil {
			return "", "", fmt.Errorf("invalid XML: %w", tokErr)
		}

		switch t := tok.(type) {
		case xml.StartElement:
			if sawDict {
				return "", "", fmt.Errorf("multiple root elements inside <plist>: <%s>", t.Name.Local)
			}
			if t.Name.Local != "dict" {
				return "", "", fmt.Errorf("expected root <dict> inside <plist>, got <%s>", t.Name.Local)
			}
			sawDict = true
			bundleID, execName, err = parseTopDict(dec)
			if err != nil {
				return "", "", err
			}
		case xml.EndElement:
			if t.Name.Local != "plist" {
				return "", "", fmt.Errorf("unexpected closing tag </%s>", t.Name.Local)
			}
			if !sawDict {
				return "", "", errors.New("<plist> contains no root <dict>")
			}
			return bundleID, execName, nil
		case xml.CharData:
			if len(bytes.TrimSpace(t)) != 0 {
				return "", "", errors.New("unexpected text inside <plist>")
			}
		case xml.Comment:
			continue
		default:
			return "", "", errors.New("unexpected XML token inside <plist>")
		}
	}
}

func parseTopDict(dec *xml.Decoder) (bundleID, execName string, err error) {
	seenKeys := make(map[string]bool)
	for {
		keyTok, tokErr := nextNonWhitespaceToken(dec)
		if tokErr == io.EOF {
			return "", "", errors.New("unclosed <dict> element")
		}
		if tokErr != nil {
			return "", "", fmt.Errorf("invalid XML: %w", tokErr)
		}

		switch t := keyTok.(type) {
		case xml.EndElement:
			if t.Name.Local != "dict" {
				return "", "", fmt.Errorf("unexpected closing tag </%s> inside <dict>", t.Name.Local)
			}
			return bundleID, execName, nil
		case xml.StartElement:
			if t.Name.Local != "key" {
				return "", "", fmt.Errorf("expected <key> in <dict>, got <%s>", t.Name.Local)
			}
			key, err := readSimpleElementText(dec, "key")
			if err != nil {
				return "", "", err
			}
			if seenKeys[key] {
				return "", "", fmt.Errorf("duplicate plist key %q", key)
			}
			seenKeys[key] = true

			valTok, tokErr := nextNonWhitespaceToken(dec)
			if tokErr == io.EOF {
				return "", "", fmt.Errorf("missing value for key %q", key)
			}
			if tokErr != nil {
				return "", "", fmt.Errorf("invalid XML: %w", tokErr)
			}
			valStart, ok := valTok.(xml.StartElement)
			if !ok {
				return "", "", fmt.Errorf("expected value element for key %q", key)
			}

			if key == "CFBundleIdentifier" || key == "CFBundleExecutable" {
				if valStart.Name.Local != "string" {
					return "", "", fmt.Errorf("expected <string> for %s, got <%s>", key, valStart.Name.Local)
				}
				val, err := readSimpleElementText(dec, "string")
				if err != nil {
					return "", "", err
				}
				if key == "CFBundleIdentifier" {
					bundleID = val
				} else {
					execName = val
				}
			} else {
				if err := skipPlistValue(dec, valStart.Name.Local); err != nil {
					return "", "", err
				}
			}
		default:
			return "", "", errors.New("unexpected XML token inside <dict>")
		}
	}
}

func skipPlistValue(dec *xml.Decoder, tag string) error {
	switch tag {
	case "true", "false", "string", "integer", "real", "data", "date":
		return skipUntilClose(dec, tag)
	case "dict":
		return skipDict(dec)
	case "array":
		return skipArray(dec)
	default:
		return fmt.Errorf("unknown plist value element <%s>", tag)
	}
}

func skipDict(dec *xml.Decoder) error {
	for {
		tok, err := nextNonWhitespaceToken(dec)
		if err == io.EOF {
			return errors.New("unclosed nested <dict>")
		}
		if err != nil {
			return fmt.Errorf("invalid XML: %w", err)
		}
		switch t := tok.(type) {
		case xml.EndElement:
			if t.Name.Local != "dict" {
				return fmt.Errorf("unexpected </%s> inside nested <dict>", t.Name.Local)
			}
			return nil
		case xml.StartElement:
			if t.Name.Local != "key" {
				return fmt.Errorf("expected <key> in nested <dict>, got <%s>", t.Name.Local)
			}
			if _, err := readSimpleElementText(dec, "key"); err != nil {
				return err
			}
			valTok, err := nextNonWhitespaceToken(dec)
			if err != nil {
				return fmt.Errorf("missing value in nested <dict>: %w", err)
			}
			valStart, ok := valTok.(xml.StartElement)
			if !ok {
				return errors.New("expected value element in nested <dict>")
			}
			if err := skipPlistValue(dec, valStart.Name.Local); err != nil {
				return err
			}
		default:
			return errors.New("unexpected XML token in nested <dict>")
		}
	}
}

func skipArray(dec *xml.Decoder) error {
	for {
		tok, err := nextNonWhitespaceToken(dec)
		if err == io.EOF {
			return errors.New("unclosed <array>")
		}
		if err != nil {
			return fmt.Errorf("invalid XML: %w", err)
		}
		switch t := tok.(type) {
		case xml.EndElement:
			if t.Name.Local != "array" {
				return fmt.Errorf("unexpected </%s> inside <array>", t.Name.Local)
			}
			return nil
		case xml.StartElement:
			if err := skipPlistValue(dec, t.Name.Local); err != nil {
				return err
			}
		default:
			return errors.New("unexpected XML token in <array>")
		}
	}
}

func skipUntilClose(dec *xml.Decoder, tag string) error {
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return fmt.Errorf("unclosed <%s> element", tag)
		}
		if err != nil {
			return fmt.Errorf("invalid XML: %w", err)
		}
		switch t := tok.(type) {
		case xml.EndElement:
			if t.Name.Local != tag {
				return fmt.Errorf("mismatched closing tag </%s> for <%s>", t.Name.Local, tag)
			}
			return nil
		case xml.StartElement:
			return fmt.Errorf("unexpected nested element <%s> inside <%s>", t.Name.Local, tag)
		}
	}
}

func readSimpleElementText(dec *xml.Decoder, tag string) (string, error) {
	var b strings.Builder
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return "", fmt.Errorf("unclosed <%s> element", tag)
		}
		if err != nil {
			return "", fmt.Errorf("invalid XML: %w", err)
		}
		switch t := tok.(type) {
		case xml.CharData:
			b.Write(t)
		case xml.EndElement:
			if t.Name.Local != tag {
				return "", fmt.Errorf("mismatched closing tag </%s> for <%s>", t.Name.Local, tag)
			}
			return b.String(), nil
		case xml.Comment:
			continue
		default:
			return "", fmt.Errorf("unexpected token inside <%s>", tag)
		}
	}
}

func nextNonWhitespaceToken(dec *xml.Decoder) (xml.Token, error) {
	for {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.CharData:
			if len(bytes.TrimSpace(t)) == 0 {
				continue
			}
			return t, nil
		case xml.Comment:
			continue
		default:
			return tok, nil
		}
	}
}
