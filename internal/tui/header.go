package tui

import "github.com/startvibecoding/mothx-tui/style"

const mothxLogo = `██   ██  ███  ████ █  █ █  █
███ ███ █   █  ██  █  █  ██
█ ███ █ █   █  ██  ████  ██
█  █  █ █   █  ██  █  █ █  █
█     █  ███   ██  █  █ █  █`

const renameNotice = "Make OSCHINA Tokens Harness eXecution"

func renderHeader(width int, version string, providerName string, modelName string, cwd string) string {
	const accent = style.Color("86")
	logoW := style.Width(mothxLogo)

	infoStyle := style.NewStyle().
		Border(style.RoundedBorder()).
		BorderForeground(accent).
		Padding(0, 0)

	line1 := style.NewStyle().Bold(true).Render("MothX (" + version + ")")
	line2 := providerName + " | " + modelName
	line3 := cwd

	infoContent := line1 + "\n" + line2 + "\n" + line3 + "\n" + renameNotice
	infoPanel := infoStyle.Render(infoContent)
	infoW := style.Width(infoPanel)

	gap := 2
	if width < logoW+infoW+gap+2 {
		// Responsive: show info panel only at full width
		fullInfo := infoStyle.Width(width - 2).Render(infoContent)
		return fullInfo
	}

	// Truncate cwd to fit
	available := width - logoW - gap - 4 // border chars
	if style.Width(line3) > available && available > 3 {
		line3 = style.NewStyle().MaxWidth(available).Render(cwd)
		infoContent = line1 + "\n" + line2 + "\n" + line3 + "\n" + renameNotice
		infoPanel = infoStyle.Render(infoContent)
	}

	logoStyled := style.NewStyle().
		Foreground(accent).
		Height(style.Height(infoPanel)).
		AlignVertical(style.Center).
		MarginRight(gap).
		Render(mothxLogo)
	return style.JoinHorizontal(style.Top, logoStyled, infoPanel)
}
