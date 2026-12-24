package main

import (
	"bufio"
	"bytes"
	"io"
	"strings"
	"testing"

	"wspr/errs"
	"wspr/internal/features/admin"
	"wspr/internal/names"

	"github.com/stretchr/testify/require"
)

func TestPrompterReadsPipedAnswers(t *testing.T) {
	p := prompter{in: bufio.NewReader(strings.NewReader("sophia@example.com\r\nsophia")), out: io.Discard}
	email, err := p.line("Email: ")
	require.NoError(t, err)
	require.Equal(t, "sophia@example.com", email)
	handle, err := p.line("Handle: ")
	require.NoError(t, err)
	require.Equal(t, "sophia", handle)
	_, err = p.line("Password: ")
	require.ErrorIs(t, err, io.EOF)
}

func TestPrompterReasksInteractively(t *testing.T) {
	var out bytes.Buffer
	answers := strings.Join([]string{
		"",
		"not-an-email",
		"sophia@example.com",
		"",
		"BAD!",
		"sophia",
		"short",
		"twelve-chars!",
		"different-one!",
		"twelve-chars!",
		"twelve-chars!",
		"",
	}, "\n")
	p := prompter{
		in:          bufio.NewReader(strings.NewReader(answers)),
		out:         &out,
		interactive: true,
	}
	email, err := p.askUntil("Email: ", admin.CheckEmail)
	require.NoError(t, err)
	require.Equal(t, "sophia@example.com", email)

	handle, err := p.askUntil("Handle: ", names.CheckHandle)
	require.NoError(t, err)
	require.Equal(t, "sophia", handle)

	password, err := p.newPassword()
	require.NoError(t, err)
	require.Equal(t, "twelve-chars!", password)
	require.Contains(t, out.String(), "Password (at least 12 characters): ")
	require.Contains(t, out.String(), errs.ErrInvalidEmail.Error())
	require.Contains(t, out.String(), errs.ErrInvalidHandle.Error())
	require.Contains(t, out.String(), errs.ErrPasswordTooShort.Error())
	require.Contains(t, out.String(), errPasswordsDiffer.Error())
}

func TestPrompterStopsOnBadPipedInput(t *testing.T) {
	p := prompter{in: bufio.NewReader(strings.NewReader("short\n")), out: io.Discard}
	_, err := p.newPassword()
	require.ErrorIs(t, err, errs.ErrPasswordTooShort)

	p = prompter{in: bufio.NewReader(strings.NewReader("\n")), out: io.Discard}
	_, err = p.askUntil("Handle: ", names.CheckHandle)
	require.ErrorIs(t, err, errs.ErrInvalidHandle)
}

func TestAdminRefusesUnknownCommands(t *testing.T) {
	for _, args := range [][]string{nil, {"delete"}, {"create", "--password=x"}} {
		require.Error(t, runAdmin(t.Context(), args))
	}
}

func TestLiveHandleFeedback(t *testing.T) {
	f := fieldState{spec: handleField()}
	s := termStyle{}

	// Initial render shows dim hint, not an error.
	lines := f.render(s)
	require.Equal(t, "? Handle: ▎", lines[0])
	require.Equal(t, "  your projects will be <handle>/<project>", lines[1])

	// Pressing Enter while empty refuses to submit and shows error feedback.
	act, _ := f.press("\r")
	require.Equal(t, actionContinue, act)
	require.Contains(t, f.render(s)[1], "✗ ")

	// Typing a reserved handle shows reserved feedback and blocks Enter.
	act, _ = f.press("admin\r")
	require.Equal(t, actionContinue, act)
	require.Equal(t, `  ✗ "admin" is reserved`, f.render(s)[1])

	// Ctrl-U clears, arrow keys are ignored, valid handle shows preview and submits.
	act, _ = f.press("\x15\x1b[Aso\x1b[Dphix\x7fa")
	require.Equal(t, actionContinue, act)
	require.Equal(t, "sophia", f.value)
	require.Equal(t, "  ✓ projects will be sophia/<project>", f.render(s)[1])

	act, _ = f.press("\r")
	require.Equal(t, actionSubmit, act)
	require.Equal(t, "✓ Handle: sophia", f.doneLine(s))
}

func TestLivePasswordAndConfirmFeedback(t *testing.T) {
	pw := fieldState{spec: passwordField()}
	s := termStyle{}

	act, _ := pw.press("12345")
	require.Equal(t, actionContinue, act)
	require.Equal(t, "? Password: •••••▎", pw.render(s)[0])
	require.Equal(t, "  ✗ 5/12 characters (7 more needed)", pw.render(s)[1])

	act, _ = pw.press("\r")
	require.Equal(t, actionContinue, act)

	act, _ = pw.press("6789012")
	require.Equal(t, actionContinue, act)
	require.Equal(t, "  ✓ 12 characters", pw.render(s)[1])

	act, _ = pw.press("\r")
	require.Equal(t, actionSubmit, act)
	require.Equal(t, "123456789012", pw.value)

	again := fieldState{spec: confirmPasswordField(pw.value)}
	act, _ = again.press("12345")
	require.Equal(t, actionContinue, act)
	require.Equal(t, "  ✗ does not match", again.render(s)[1])

	act, _ = again.press("6789012")
	require.Equal(t, actionContinue, act)
	require.Equal(t, "  ✓ matches", again.render(s)[1])

	act, _ = again.press("\r")
	require.Equal(t, actionSubmit, act)
}

func TestLiveFieldCancel(t *testing.T) {
	for _, key := range []string{"\x03", "\x04", "\x1b"} {
		f := fieldState{spec: emailField()}
		act, _ := f.press(key)
		require.Equal(t, actionCancel, act)
	}
}
