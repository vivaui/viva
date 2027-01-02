package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivaui/viva/tools/appimage"
	"github.com/vivaui/viva/tools/debpkg"
	"github.com/vivaui/viva/tools/linuxicon"
	"github.com/vivaui/viva/tools/manifest"
	"github.com/vivaui/viva/tools/pkgbuild"
	"github.com/vivaui/viva/tools/rpmpkg"
	"github.com/vivaui/viva/tools/tarball"
)

// The desktop loads its libraries dynamically. Package both display paths
// so the installed program can run in X11 and Wayland sessions. Extensions
// and drivers with CPU or core-protocol fallbacks remain optional.
var linuxRuntimeDepends = []string{
	"libxcb1", "libcairo2",
	"libfontconfig1", "libpango-1.0-0", "libpangocairo-1.0-0", "libglib2.0-0",
}

// linuxRuntimeRecommends are the optional capabilities an install gets by
// default: pointers that follow the desktop's cursor theme and size through
// libxcb-cursor, and GPU acceleration through the Vulkan loader. Both have a
// fallback — the X cursor font's fixed glyph and the CPU renderer — so neither
// is required to start, but without the cursor library a HiDPI desktop shows a
// pointer many times smaller than its own.
var linuxRuntimeRecommends = []string{"libxcb-cursor0", "libvulkan1"}

// linuxArchRuntimeDepends are the same libraries under Arch's names.
var linuxArchRuntimeDepends = []string{
	"libxcb", "cairo", "fontconfig", "pango", "glib2", "gtk3",
}

// linuxArchRuntimeRecommends are the optional packages under Arch's names. Arch's
// optdepends carry their reason, which pacman shows.
var linuxArchRuntimeRecommends = []string{
	"libxcb-cursor: pointers that follow the desktop cursor theme and size; without it the pointer uses a fixed small glyph",
	"vulkan-icd-loader: GPU acceleration; without it the application draws on the CPU",
}

// linuxRPMRuntimeDepends names the shared-library capabilities that RPM's library
// packages provide for the same set. Distribution package names differ; both
// supported targets are 64-bit. These dlopen libraries are invisible to normal ELF
// dependency scanning. IME, WebKit, the fallback-loaded XCB extensions and
// the GPU driver remain optional and are not forced on every app.
var linuxRPMRuntimeDepends = []string{
	"libxcb.so.1()(64bit)", "libcairo.so.2()(64bit)", "libgtk-3.so.0()(64bit)",
	"libfontconfig.so.1()(64bit)", "libpango-1.0.so.0()(64bit)",
	"libpangocairo-1.0.so.0()(64bit)", "libgobject-2.0.so.0()(64bit)",
}

// linuxRPMRuntimeRecommends are the optional capabilities RPM recommends: the
// cursor theme library and the GPU loader.
var linuxRPMRuntimeRecommends = []string{"libxcb-cursor.so.0()(64bit)", "libvulkan.so.1()(64bit)"}

// linuxApplication describes the application for the Debian and RPM packages:
// both install the same files, so they share one description.
func linuxApplication(plan buildPlan, program []byte, category string, icons []linuxicon.Rendition) debpkg.Package {
	loaded := plan.manifest
	maintainer := loaded.Linux.Maintainer
	if maintainer == "" {
		maintainer = loaded.App.Name
	}
	return debpkg.Package{
		Executable: plan.executable, ID: loaded.App.ID, Name: loaded.App.Name, Version: strings.Replace(loaded.App.Version, "-", "~", 1), Arch: plan.arch,
		Maintainer: maintainer, Homepage: loaded.Linux.Homepage, Comment: loaded.Linux.Comment, Category: category,
		Keywords: loaded.Linux.Keywords, Locales: loaded.Linux.Locales,
		URLSchemes: loaded.App.URLSchemes, FileTypes: linuxFileTypes(loaded.App.FileTypes),
		Program: program, Icons: icons,
	}
}

// packageLinux builds the program and writes the Linux packages asked for: a
// .tar.gz with an install script, a .deb, an .rpm, a PKGBUILD with its .SRCINFO
// for an Arch binary package, and an AppImage. Each is written beside its final
// name and renamed once every one of them is complete, so a failure leaves
// earlier output alone.
func packageLinux(request packageRequest) error {
	plan, loaded, output := request.plan, request.plan.manifest, request.output
	dest := request.out
	if dest == "" {
		dest = loaded.Path(loaded.Build.Out)
	}
	dest, err := filepath.Abs(dest)
	if err != nil {
		return err
	}
	if info, err := os.Stat(dest); err == nil && !info.IsDir() {
		return fmt.Errorf("%s is a file; for Linux packages -o names the output directory", displayPath(dest))
	}

	// The icon is checked before the long build, as the macOS bundle does.
	var icons []linuxicon.Rendition
	iconPath, iconPixels := "", 0
	if loaded.App.Icon != "" {
		if iconPath, err = filepath.Abs(loaded.Path(loaded.App.Icon)); err != nil {
			return err
		}
		if icons, iconPixels, err = loadLinuxIcon(iconPath); err != nil {
			return err
		}
	}
	extras, err := extraFiles(request.fileArgs, loaded)
	if err != nil {
		return err
	}
	// Name checks that do not need the build.
	debName := ""
	if request.wants("deb") {
		if _, err := debpkg.PackageName(plan.executable); err != nil {
			return err
		}
	}
	var appimageRuntime []byte
	if request.wants("appimage") {
		if loaded.App.Icon == "" {
			return fmt.Errorf("an AppImage needs an application icon: set [app] icon in %s", manifest.FileName)
		}
		if request.appimageRuntime == "" {
			return errors.New("the appimage format needs --appimage-runtime FILE: the AppImage type 2 runtime ELF for linux/" + plan.arch + " from AppImage/type2-runtime")
		}
		appimageRuntime, err = os.ReadFile(request.appimageRuntime)
		if err != nil {
			return fmt.Errorf("reading the AppImage runtime: %w", err)
		}
		if _, err := appimage.CheckRuntime(appimageRuntime, plan.arch); err != nil {
			return err
		}
	}

	if err := request.build(); err != nil {
		return err
	}
	program, err := os.ReadFile(request.program)
	if err != nil {
		return err
	}

	files := make([]tarball.File, len(extras))
	for i, file := range extras {
		data, err := os.ReadFile(file.Source)
		if err != nil {
			return err
		}
		files[i] = tarball.File{Path: file.Destination, Data: data, Mode: 0o644}
		if info, err := os.Stat(file.Source); err == nil && info.Mode()&0o111 != 0 {
			files[i].Mode = 0o755
		}
	}

	category := loaded.Linux.LinuxCategory()
	type artifact struct {
		label, temporary, final string
	}
	var artifacts []artifact
	cleanup := true
	defer func() {
		if cleanup {
			for _, item := range artifacts {
				_ = os.Remove(item.temporary)
			}
		}
	}()
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	// write writes one artifact and returns its SHA-256, which the PKGBUILD
	// needs for the archive it installs.
	write := func(label, name string, build func(io.Writer) error) (string, error) {
		final := filepath.Join(dest, name)
		file, err := os.CreateTemp(dest, "."+name+".viva-tmp-*")
		if err != nil {
			return "", err
		}
		item := artifact{label: label, temporary: file.Name(), final: final}
		artifacts = append(artifacts, item)
		digest := sha256.New()
		if err := build(io.MultiWriter(file, digest)); err != nil {
			file.Close()
			return "", err
		}
		if err := file.Chmod(0o644); err != nil {
			file.Close()
			return "", err
		}
		if err := file.Close(); err != nil {
			return "", err
		}
		return hex.EncodeToString(digest.Sum(nil)), nil
	}

	var largest linuxicon.Rendition
	if len(icons) > 0 {
		largest = linuxicon.Largest(icons)
	}
	tarballName, tarballHash := "", ""
	if request.wants("tar.gz") || request.wants("pkgbuild") {
		spec := tarball.Linux{
			Executable: plan.executable, Name: loaded.App.Name, Version: loaded.App.Version, Arch: plan.arch,
			Comment: loaded.Linux.Comment, Category: category, Keywords: loaded.Linux.Keywords, Locales: loaded.Linux.Locales,
			URLSchemes: loaded.App.URLSchemes, FileTypes: linuxFileTypes(loaded.App.FileTypes), Program: program, Extra: files,
		}
		if largest.Pixels > 0 {
			spec.Icon, spec.IconPixels = largest.PNG, largest.Pixels
		}
		tarballName = spec.Directory() + ".tar.gz"
		tarballHash, err = write("tar.gz", tarballName, spec.Write)
		if err != nil {
			return err
		}
	}
	if request.wants("deb") {
		spec := linuxApplication(plan, program, category, icons)
		spec.Extra = files
		spec.Depends = debDepends(loaded.Linux.Depends)
		spec.Recommends = append(debRecommends(loaded.Linux.Depends), loaded.Linux.Recommends...)
		if debName, err = spec.FileName(); err != nil {
			return err
		}
		if _, err := write("deb", debName, spec.Write); err != nil {
			return err
		}
	}
	if request.wants("rpm") {
		spec := rpmpkg.Package{
			App:        linuxApplication(plan, program, category, icons),
			Requires:   linuxRPMRuntimeDepends,
			Recommends: linuxRPMRuntimeRecommends,
		}
		spec.App.Extra = files
		rpmName, err := spec.FileName()
		if err != nil {
			return err
		}
		if _, err := write("rpm", rpmName, spec.Write); err != nil {
			return err
		}
	}
	if request.wants("appimage") {
		spec := appimage.Spec{
			Executable: plan.executable, Name: loaded.App.Name, Version: loaded.App.Version, Arch: plan.arch,
			Comment: loaded.Linux.Comment, Category: category, Keywords: loaded.Linux.Keywords, Locales: loaded.Linux.Locales,
			URLSchemes: loaded.App.URLSchemes, FileTypes: linuxFileTypes(loaded.App.FileTypes),
			Program: program, Icons: icons, Extra: files, Modified: tarball.SourceDate(),
		}
		appimageName, err := spec.FileName()
		if err != nil {
			return err
		}
		if _, err := write("appimage", appimageName, func(output io.Writer) error {
			return spec.Write(output, appimageRuntime)
		}); err != nil {
			return err
		}
	}
	if request.wants("pkgbuild") {
		maintainer := loaded.Linux.Maintainer
		if maintainer == "" {
			maintainer = loaded.App.Name
		}
		// Arch sorts a letter suffix before the final version, but a separated suffix after it.
		// Use a fixed letter prefix so numeric prerelease identifiers also sort before the final.
		pkgver := strings.Replace(loaded.App.Version, "-", "pre.", 1)
		spec := pkgbuild.Package{
			Executable: plan.executable, ID: loaded.App.ID, Name: loaded.App.Name, Version: pkgver, Arch: plan.arch,
			Maintainer: maintainer, Homepage: loaded.Linux.Homepage, Comment: loaded.Linux.Comment,
			Depends: archDepends(loaded.Linux.ArchDepends), OptDepends: archOptDepends(loaded.Linux.ArchDepends),
			Archive: tarballName, SHA256: tarballHash,
			SourceURL: request.pkgbuildURL, IconPixels: largest.Pixels,
		}
		text, err := spec.PKGBUILD()
		if err != nil {
			return err
		}
		if _, err := write("pkgbuild", "PKGBUILD", func(w io.Writer) error {
			_, err := w.Write(text)
			return err
		}); err != nil {
			return err
		}
		srcinfo, err := spec.SRCINFO()
		if err != nil {
			return err
		}
		if _, err := write("srcinfo", ".SRCINFO", func(w io.Writer) error {
			_, err := w.Write(srcinfo)
			return err
		}); err != nil {
			return err
		}
	}

	for _, item := range artifacts {
		if err := os.Rename(item.temporary, item.final); err != nil {
			return err
		}
	}
	cleanup = false

	fmt.Fprintf(output, "packaged %s\n", displayPath(dest))
	fmt.Fprintf(output, "  app      %s %s (%s)\n", loaded.App.Name, loaded.App.Version, loaded.App.ID)
	fmt.Fprintf(output, "  target   linux/%s\n", plan.arch)
	if len(plan.tags) > 0 {
		fmt.Fprintf(output, "  tags     %s\n", strings.Join(plan.tags, ","))
	}
	fmt.Fprintf(output, "  program  %s%s\n", formatSize(int64(len(program))), sizeNote(plan, int64(len(program))))
	switch {
	case iconPath == "":
		fmt.Fprintf(output, "  icon     none (set [app] icon in %s)\n", manifest.FileName)
	case iconPixels < linuxicon.Recommended:
		fmt.Fprintf(output, "  icon     %s (%d px; %d px is recommended)\n", displayPath(iconPath), iconPixels, linuxicon.Recommended)
	default:
		fmt.Fprintf(output, "  icon     %s\n", displayPath(iconPath))
	}
	reportOpening(output, loaded.App, "linux", true)
	for _, item := range artifacts {
		if err := reportArchive(output, item.label, item.final); err != nil {
			return err
		}
	}
	fmt.Fprintln(output, "  signing  none: the packages are not signed")
	return nil
}

// debLibraries returns the libraries the manifest does not name itself.
func debLibraries(libraries, own []string) []string {
	found := make([]string, 0, len(libraries))
	for _, library := range libraries {
		named := false
		for _, dependency := range own {
			if strings.Fields(dependency)[0] == library {
				named = true
			}
		}
		if !named {
			found = append(found, library)
		}
	}
	return found
}

// debDepends puts the libraries the program opens at run time before the
// application's own dependencies, skipping any the manifest names itself.
func debDepends(own []string) []string {
	depends := debLibraries(linuxRuntimeDepends, own)
	// The same GTK 3 ABI is packaged under two names across the time64 transition.
	if len(debLibraries([]string{"libgtk-3-0", "libgtk-3-0t64"}, own)) == 2 {
		depends = append(depends, "libgtk-3-0t64 | libgtk-3-0")
	}
	return append(depends, own...)
}

// debRecommends names the packages that add capability without being required,
// skipping any the manifest names as a dependency itself.
func debRecommends(own []string) []string {
	return debLibraries(linuxRuntimeRecommends, own)
}

// archDepends is debDepends for Arch, whose package names differ and whose
// relations may be written without spaces (libxcb>=1.16).
func archDepends(own []string) []string {
	depends := make([]string, 0, len(linuxArchRuntimeDepends)+len(own))
	for _, library := range linuxArchRuntimeDepends {
		named := false
		for _, dependency := range own {
			if archDependencyName(dependency) == library {
				named = true
			}
		}
		if !named {
			depends = append(depends, library)
		}
	}
	seen := make(map[string]bool, len(depends)+len(own))
	for _, dependency := range depends {
		seen[archDependencyName(dependency)] = true
	}
	for _, dependency := range own {
		if name := archDependencyName(dependency); !seen[name] {
			seen[name] = true
			depends = append(depends, dependency)
		}
	}
	return depends
}

// archOptDepends is the optional half of archDepends: packages the manifest
// does not name as a dependency itself. Arch writes a reason after a colon.
func archOptDepends(own []string) []string {
	optional := make([]string, 0, len(linuxArchRuntimeRecommends))
	for _, library := range linuxArchRuntimeRecommends {
		named := false
		for _, dependency := range own {
			if archDependencyName(dependency) == archOptDependencyName(library) {
				named = true
			}
		}
		if !named {
			optional = append(optional, library)
		}
	}
	return optional
}

// archOptDependencyName is an optdepends entry's package name, before the
// description after its colon.
func archOptDependencyName(dependency string) string {
	name, _, _ := strings.Cut(dependency, ":")
	return strings.TrimSpace(name)
}

// archDependencyName is the package name of an Arch dependency without its
// version relation.
func archDependencyName(dependency string) string {
	for _, relation := range []string{">=", "<=", ">", "<", "="} {
		if before, _, ok := strings.Cut(dependency, relation); ok {
			return strings.TrimSpace(before)
		}
	}
	return strings.TrimSpace(dependency)
}

// loadLinuxIcon reads the [app] icon, which must be a PNG, and renders its
// hicolor sizes.
func loadLinuxIcon(path string) ([]linuxicon.Rendition, int, error) {
	if !strings.EqualFold(filepath.Ext(path), ".png") {
		return nil, 0, fmt.Errorf("the icon %s must be a .png file for Linux packages", path)
	}
	source, err := os.ReadFile(path)
	if err != nil {
		return nil, 0, fmt.Errorf("reading the icon: %w", err)
	}
	renditions, pixels, err := linuxicon.Render(source)
	if err != nil {
		return nil, 0, fmt.Errorf("%s: %w", path, err)
	}
	return renditions, pixels, nil
}
