// Copyright (C) 2026 crawter
// All rights reserved.

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var commentBlock = regexp.MustCompile(`(?s)/\*.*?\*/`)

func dependencyNotices(ctx context.Context, checkout string) (_ map[string][]byte, err error) {
	defer mon.Task()(&ctx)(&err)

	command := exec.CommandContext(ctx, "go", "list", "-mod=readonly", "-m", "-json", "all")
	command.Dir, command.Env = checkout, buildEnvironment(ctx)
	data, err := command.Output()
	if err != nil {
		return nil, fmt.Errorf("locate cached dependency notices: %w", err)
	}
	rootCommand := exec.CommandContext(ctx, "go", "env", "GOROOT")
	rootCommand.Dir, rootCommand.Env = checkout, buildEnvironment(ctx)
	rootOutput, err := rootCommand.Output()
	if err != nil {
		return nil, fmt.Errorf("locate Go distribution: %w", err)
	}
	goRoot := strings.TrimSpace(string(rootOutput))
	if goRoot == "" {
		return nil, errors.New("go env GOROOT returned an empty path")
	}
	goLicense, err := os.ReadFile(filepath.Join(goRoot, "LICENSE"))
	if err != nil {
		return nil, err
	}
	notices := map[string][]byte{"licenses/go.txt": goLicense}
	decoder := json.NewDecoder(bytes.NewReader(data))
	for {
		var module struct {
			Path    string
			Version string
			Dir     string
			Main    bool
			Replace *json.RawMessage
		}
		if err = decoder.Decode(&module); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, err
		}
		if module.Main {
			continue
		}
		if module.Replace != nil || module.Dir == "" || module.Version == "" {
			return nil, fmt.Errorf("%s: cached, versioned, unreplaced dependency required", module.Path)
		}
		text, readErr := moduleNotices(ctx, module.Dir)
		if readErr != nil {
			return nil, readErr
		}
		name := strings.NewReplacer("/", "-", ".", "-").Replace(module.Path)
		notices["licenses/"+name+".txt"] = append([]byte(module.Path+" "+module.Version+"\n\n"), text...)
	}
	return notices, nil
}

func moduleNotices(ctx context.Context, directory string) (_ []byte, err error) {
	defer mon.Task()(&ctx)(&err)

	root, err := os.OpenRoot(directory)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	var output bytes.Buffer
	err = fs.WalkDir(root.FS(), ".", func(name string, item fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if item.IsDir() {
			return nil
		}
		base := strings.ToUpper(item.Name())
		licence := strings.HasPrefix(base, "LICENSE") || strings.HasPrefix(base, "NOTICE") || strings.HasPrefix(base, "COPYING")
		source := strings.HasSuffix(name, ".h") || strings.HasSuffix(name, ".c")
		if !licence && !source {
			return nil
		}
		data, readErr := root.ReadFile(name)
		if readErr != nil {
			return readErr
		}
		if source {
			data = legalComments(data)
		}
		if len(data) != 0 {
			output.WriteString("--- " + name + " ---\n")
			output.Write(data)
			output.WriteString("\n\n")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if output.Len() == 0 {
		return nil, fmt.Errorf("no licence notice found in %s", directory)
	}
	return output.Bytes(), nil
}

// legalComments keeps upstream legal text verbatim, not the native source code.
func legalComments(source []byte) []byte {
	var output bytes.Buffer
	for _, block := range commentBlock.FindAll(source, -1) {
		lower := bytes.ToLower(block)
		if bytes.Contains(lower, []byte("copyright")) || bytes.Contains(lower, []byte("license")) || bytes.Contains(lower, []byte("permission is hereby")) {
			output.Write(block)
			output.WriteByte('\n')
		}
	}
	return output.Bytes()
}
