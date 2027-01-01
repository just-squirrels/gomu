package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type HighlightStyle struct {
	Bold       bool   `json:"bold"`
	Italic     bool   `json:"italic"`
	Underline  bool   `json:"underline"`
	Foreground string `json:"foreground"`
	Background string `json:"background"`
}

type Highlight struct {
	Pattern   string         `json:"pattern"`
	Style     HighlightStyle `json:"style"`
	WholeLine bool           `json:"whole_line"`
}

type Character struct {
	Name       string      `json:"name"`
	Password   string      `json:"password"`
	Highlights []Highlight `json:"highlights"`
}

type World struct {
	Name       string      `json:"name"`
	Host       string      `json:"host"`
	SSL        bool        `json:"ssl"`
	Characters []Character `json:"characters"`
	Highlights []Highlight `json:"highlights"`
	Character  Character   `json:"-"`
}

type Config struct {
	Worlds     []World
	Highlights []Highlight
}

func (w World) Address() string {
	return w.Host
}

func (w World) DisplayName() string {
	if w.Name != "" {
		return w.Name
	}
	return w.Address()
}

type Options struct {
	ConfigPath string
	Selector   string
	Name       string
	DirectSet  bool
	Host       string
	WorldName  string
	SSL        bool
}

type fileWorld struct {
	Name       string      `json:"name"`
	Host       string      `json:"host"`
	SSL        bool        `json:"ssl"`
	Characters []Character `json:"characters"`
	Highlights []Highlight `json:"highlights"`
}

type fileConfig struct {
	Worlds     []fileWorld `json:"worlds"`
	World      *fileWorld  `json:"world"`
	Name       string      `json:"name"`
	Host       string      `json:"host"`
	SSL        bool        `json:"ssl"`
	Characters []Character `json:"characters"`
	Highlights []Highlight `json:"highlights"`
}

func Resolve(opts Options) (Config, *World, error) {
	if opts.ConfigPath != "" {
		if opts.DirectSet {
			return Config{}, nil, errors.New("--config cannot be combined with individual connection flags")
		}
		loaded, err := loadFile(opts.ConfigPath)
		if err != nil {
			return Config{}, nil, err
		}
		selected, err := selectWorld(loaded.Worlds, opts.Selector)
		if err != nil {
			return Config{}, nil, err
		}
		selected, err = selectCharacter(selected, opts.Name)
		return loaded, selected, err
	}

	if opts.Selector != "" {
		return Config{}, nil, errors.New("--world requires --config")
	}
	if opts.Name != "" {
		return Config{}, nil, errors.New("--name requires --config")
	}
	if opts.Host == "" {
		if opts.DirectSet {
			return Config{}, nil, errors.New("--host is required when using individual connection flags")
		}
		return Config{}, nil, nil
	}

	host, err := NormalizeHost(opts.Host)
	if err != nil {
		return Config{}, nil, err
	}
	world := World{
		Name: strings.TrimSpace(opts.WorldName),
		Host: host,
		SSL:  opts.SSL,
	}
	if err := validateWorld(world); err != nil {
		return Config{}, nil, err
	}
	return Config{Worlds: []World{world}}, &world, nil
}

func loadFile(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var raw fileConfig
	if err := decoder.Decode(&raw); err != nil {
		return Config{}, fmt.Errorf("parse config %s: %w", path, err)
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return Config{}, fmt.Errorf("parse config %s: multiple JSON values", path)
		}
		return Config{}, fmt.Errorf("parse config %s: trailing data: %w", path, err)
	}

	if raw.World != nil && len(raw.Worlds) > 0 {
		return Config{}, errors.New("config cannot contain both world and worlds")
	}
	if (raw.World != nil || len(raw.Worlds) > 0) && (raw.Name != "" || raw.Host != "" || raw.SSL || raw.Characters != nil) {
		return Config{}, errors.New("top-level connection fields cannot be combined with world or worlds")
	}
	if err := validateHighlights(raw.Highlights); err != nil {
		return Config{}, fmt.Errorf("global %w", err)
	}

	var entries []fileWorld
	switch {
	case raw.World != nil:
		entries = []fileWorld{*raw.World}
	case len(raw.Worlds) > 0:
		entries = raw.Worlds
	default:
		entries = []fileWorld{{Name: raw.Name, Host: raw.Host, SSL: raw.SSL, Characters: raw.Characters}}
	}

	worlds := make([]World, 0, len(entries))
	seen := make(map[string]struct{})
	for i, entry := range entries {
		host, err := NormalizeHost(entry.Host)
		if err != nil {
			return Config{}, fmt.Errorf("world %d: %w", i+1, err)
		}
		for index := range entry.Characters {
			entry.Characters[index].Name = strings.TrimSpace(entry.Characters[index].Name)
		}
		world := World{
			Name: strings.TrimSpace(entry.Name), Host: host,
			SSL: entry.SSL, Characters: entry.Characters,
			Highlights: mergeHighlights(raw.Highlights, entry.Highlights),
		}
		if err := validateWorld(world); err != nil {
			return Config{}, fmt.Errorf("world %d: %w", i+1, err)
		}
		key := strings.ToLower(world.DisplayName())
		if _, exists := seen[key]; exists {
			return Config{}, fmt.Errorf("duplicate world name %q", world.DisplayName())
		}
		seen[key] = struct{}{}
		worlds = append(worlds, world)
	}
	if len(worlds) == 0 {
		return Config{}, errors.New("config does not define a world")
	}
	return Config{Worlds: worlds, Highlights: raw.Highlights}, nil
}

func NormalizeHost(host string) (string, error) {
	host = strings.TrimSpace(host)
	if host == "" {
		return "", errors.New("host is required")
	}
	domain, portText, err := net.SplitHostPort(host)
	if err != nil {
		return "", fmt.Errorf("invalid host %q: expected domain:port", host)
	}
	if domain == "" {
		return "", errors.New("host domain is required")
	}
	if strings.ContainsAny(domain, "\r\n\x00") {
		return "", errors.New("host domain contains invalid characters")
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return "", fmt.Errorf("host port must be between 1 and 65535 (got %q)", portText)
	}
	return net.JoinHostPort(domain, strconv.Itoa(port)), nil
}

func validateWorld(world World) error {
	if _, err := NormalizeHost(world.Host); err != nil {
		return err
	}
	if err := validateHighlights(world.Highlights); err != nil {
		return err
	}
	seen := make(map[string]struct{})
	for index, character := range world.Characters {
		if character.Name == "" {
			return fmt.Errorf("character %d: name is required", index+1)
		}
		if character.Password == "" {
			return fmt.Errorf("character %s: password is required", character.Name)
		}
		if err := validateHighlights(character.Highlights); err != nil {
			return fmt.Errorf("character %s: %w", character.Name, err)
		}
		key := strings.ToLower(character.Name)
		if _, exists := seen[key]; exists {
			return fmt.Errorf("duplicate character name %q", character.Name)
		}
		seen[key] = struct{}{}
	}
	return nil
}

func validateHighlights(highlights []Highlight) error {
	for index, highlight := range highlights {
		if _, err := regexp.Compile(highlight.Pattern); err != nil {
			return fmt.Errorf("highlight %d: invalid pattern: %w", index+1, err)
		}
	}
	return nil
}

func mergeHighlights(groups ...[]Highlight) []Highlight {
	var merged []Highlight
	for _, group := range groups {
		merged = append(merged, group...)
	}
	return merged
}

func selectWorld(worlds []World, selector string) (*World, error) {
	if selector == "" {
		if len(worlds) == 1 {
			world := worlds[0]
			return &world, nil
		}
		return nil, nil
	}
	for _, world := range worlds {
		if strings.EqualFold(world.DisplayName(), selector) {
			selected := world
			return &selected, nil
		}
	}
	names := make([]string, 0, len(worlds))
	for _, world := range worlds {
		names = append(names, world.DisplayName())
	}
	sort.Strings(names)
	return nil, fmt.Errorf("world %q not found (available: %s)", selector, strings.Join(names, ", "))
}

func selectCharacter(selected *World, selector string) (*World, error) {
	selector = strings.TrimSpace(selector)
	if selector == "" {
		return selected, nil
	}
	if selected == nil {
		return nil, errors.New("--name requires --world when the config contains multiple worlds")
	}
	for _, character := range selected.Characters {
		if strings.EqualFold(character.Name, selector) {
			selected.Character = character
			selected.Highlights = mergeHighlights(selected.Highlights, character.Highlights)
			return selected, nil
		}
	}
	if len(selected.Characters) == 0 {
		return nil, fmt.Errorf("world %q has no configured characters", selected.DisplayName())
	}
	names := make([]string, 0, len(selected.Characters))
	for _, character := range selected.Characters {
		names = append(names, character.Name)
	}
	sort.Strings(names)
	return nil, fmt.Errorf("character %q not found in world %s (available: %s)", selector, selected.DisplayName(), strings.Join(names, ", "))
}
