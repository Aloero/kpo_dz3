package reportcli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"
	"vishbuild/internal/shared/httpx"
	"vishbuild/internal/shared/wire"
)

func Run(ctx context.Context, args []string, out, errOut io.Writer) error {
	flags := flag.NewFlagSet("reports", flag.ContinueOnError)
	flags.SetOutput(errOut)
	gateway := flags.String("gateway", "http://localhost:8080", "Адрес API Gateway")
	id := flags.String("assignment", "", "ID задания (обязательно)")
	student := flags.String("student", "", "Фильтр по ID студента")
	view := flags.String("view", "latest", "latest (последние попытки) или history (все попытки)")

	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	if flags.NArg() != 0 || strings.TrimSpace(*id) == "" {
		return errors.New("укажите ID задания: -assignment <id>")
	}
	if *view != "latest" && *view != "history" {
		return errors.New("-view: допустимы только latest и history")
	}

	base, err := url.Parse(*gateway)
	if err != nil ||
		(base.Scheme != "http" && base.Scheme != "https") ||
		base.Host == "" ||
		base.RawQuery != "" ||
		base.Fragment != "" {
		return errors.New("-gateway: укажите корректный HTTP(S) адрес")
	}

	endpoint := strings.TrimRight(base.String(), "/") +
		"/assignments/" +
		url.PathEscape(strings.TrimSpace(*id))
	client := &http.Client{Timeout: 35 * time.Second}

	var assignment wire.Assignment
	if err := httpx.Do(ctx, client, http.MethodGet, endpoint, nil, &assignment); err != nil {
		return fmt.Errorf("не удалось получить задание: %w", err)
	}

	query := url.Values{"view": {*view}}
	if *student != "" {
		query.Set("student_id", *student)
	}

	var reports []wire.Report
	if err := httpx.Do(ctx, client, http.MethodGet,
		endpoint+"/reports?"+query.Encode(), nil, &reports); err != nil {
		return fmt.Errorf("не удалось получить отчёты: %w", err)
	}
	return render(out, assignment, reports, *view)
}

func render(out io.Writer, assignment wire.Assignment, reports []wire.Report, view string) error {
	var b strings.Builder
	passed := 0
	for _, report := range reports {
		if report.Success {
			passed++
		}
	}

	fmt.Fprintf(&b,
		"ВышBuild | %s\nЗадание: %s | Стратегия: %s\n",
		safe(assignment.Name), safe(assignment.ID), safe(assignment.StrategyID))
	if view == "history" {
		fmt.Fprintln(&b, "Все попытки")
	} else {
		fmt.Fprintln(&b, "Последние попытки")
	}
	fmt.Fprintf(&b, "Отчётов: %d | Успешных: %d | Неуспешных: %d\n",
		len(reports), passed, len(reports)-passed)

	if len(reports) == 0 {
		fmt.Fprintln(&b, "Пока нет завершённых проверок.")
	} else {
		const width = 20
		filled := passed * width / len(reports)
		fmt.Fprintf(&b, "[%s%s] %.0f%% успешно\n",
			strings.Repeat("█", filled),
			strings.Repeat("░", width-filled),
			100*float64(passed)/float64(len(reports)))
	}

	for _, report := range reports {
		status := "✗ Не прошло проверку"
		if report.Success {
			status = "✓ Успешно"
		}
		fmt.Fprintln(&b, strings.Repeat("─", 56))
		fmt.Fprintf(&b,
			"%s | %s\nСдача: %s\nID сдачи: %s\nID отчёта: %s\n",
			status,
			safe(report.StudentID),
			report.SubmittedAt.Format("2006-01-02 15:04:05 MST"),
			safe(report.SubmissionID),
			safe(report.ID))
		for _, detail := range report.Details {
			fmt.Fprintf(&b, "  • %s\n", safe(detail))
		}
	}

	_, err := io.WriteString(out, b.String())
	return err
}

func safe(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}
