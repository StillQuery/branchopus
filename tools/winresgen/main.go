package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func parseVersion4(v string) [4]uint16 {
	var out [4]uint16
	parts := strings.Split(strings.TrimPrefix(strings.TrimSpace(v), "v"), ".")
	for i := 0; i < len(parts) && i < 4; i++ {
		n, err := strconv.ParseUint(parts[i], 10, 16)
		must(err)
		out[i] = uint16(n)
	}
	return out
}

func main() {
	if len(os.Args) != 5 {
		panic("usage: winresgen <icon.ico> <manifest.xml> <output.syso> <version>")
	}

	verStr := strings.TrimPrefix(strings.TrimSpace(os.Args[4]), "v")
	ver4 := parseVersion4(verStr)

	iconFile, err := os.Open(os.Args[1])
	must(err)
	defer iconFile.Close()
	icon, err := winres.LoadICO(iconFile)
	must(err)

	manifestData, err := os.ReadFile(os.Args[2])
	must(err)
	renderedManifest := strings.NewReplacer(
		"{{.Name}}", "Branchopus",
		"{{.Info.ProductVersion}}", verStr,
	).Replace(string(manifestData))
	manifest, err := winres.AppManifestFromXML([]byte(renderedManifest))
	must(err)

	var resources winres.ResourceSet
	must(resources.SetIcon(winres.RT_ICON, icon))
	resources.SetManifest(manifest)

	info := version.Info{
		FileVersion:    ver4,
		ProductVersion: ver4,
	}
	values := map[string]string{
		version.ProductVersion:   verStr,
		version.FileVersion:      verStr + ".0",
		version.CompanyName:      "StillQuery",
		version.FileDescription:  "Branchopus local folder tree viewer",
		version.LegalCopyright:   "Copyright (c) 2026 StillQuery",
		version.ProductName:      "Branchopus",
		version.OriginalFilename: "Branchopus.exe",
		version.Comments:         "A lightweight local folder tree viewer.",
	}
	for key, value := range values {
		must(info.Set(version.LangNeutral, key, value))
	}
	resources.SetVersionInfo(info)

	output, err := os.Create(os.Args[3])
	must(err)
	defer output.Close()
	must(resources.WriteObject(output, winres.ArchAMD64))
	fmt.Println(os.Args[3])
}
