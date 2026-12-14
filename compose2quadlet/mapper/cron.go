package mapper

import (
	"fmt"
	"strconv"
	"strings"
)

// dowNames maps cron day-of-week values to systemd calendar weekday names.
var dowNames = map[string]string{
	"0": "Sun", "1": "Mon", "2": "Tue", "3": "Wed",
	"4": "Thu", "5": "Fri", "6": "Sat", "7": "Sun",
	"sun": "Sun", "mon": "Mon", "tue": "Tue", "wed": "Wed",
	"thu": "Thu", "fri": "Fri", "sat": "Sat",
}

var monthNames = map[string]string{
	"1": "01", "2": "02", "3": "03", "4": "04",
	"5": "05", "6": "06", "7": "07", "8": "08",
	"9": "09", "10": "10", "11": "11", "12": "12",
	"jan": "01", "feb": "02", "mar": "03", "apr": "04",
	"may": "05", "jun": "06", "jul": "07", "aug": "08",
	"sep": "09", "oct": "10", "nov": "11", "dec": "12",
}

// specialCronShorthands maps @-shorthand cron expressions to systemd
// calendar expressions (MAP-30).
var specialCronShorthands = map[string]string{
	"@hourly":   "*-*-* *:00:00",
	"@daily":    "*-*-* 00:00:00",
	"@weekly":   "Sun *-*-* 00:00:00",
	"@monthly":  "*-*-01 00:00:00",
	"@yearly":   "*-*-01 00:00:00",
	"@annually": "*-*-01 00:00:00",
	"@midnight": "*-*-* 00:00:00",
}

// CronToSystemdCalendar converts a cron expression to systemd calendar
// format (D11): the weekday comes first and the timezone is appended last
// by the caller.
//
// Cron combines day-of-month and day-of-week with OR; systemd ANDs them.
// When both are restricted, the result is two calendar expressions
// separated by a newline, which the caller emits as two OnCalendar= lines
// (OR semantics).
func CronToSystemdCalendar(cron string) (string, error) {
	cron = strings.TrimSpace(cron)
	if strings.HasPrefix(cron, "@") {
		expr, ok := specialCronShorthands[strings.ToLower(cron)]
		if !ok {
			return "", fmt.Errorf("unsupported cron shorthand %q (supported: @hourly, @daily, @weekly, @monthly, @yearly, @midnight; @reboot maps to OnBootSec)", cron)
		}
		return expr, nil
	}

	fields := strings.Fields(cron)
	if len(fields) != 5 {
		return "", fmt.Errorf("invalid cron expression: expected 5 fields, got %d", len(fields))
	}

	minute, hour, dom, month, dow := fields[0], fields[1], fields[2], fields[3], fields[4]

	timePart, err := convertTimePart(hour, minute)
	if err != nil {
		return "", err
	}

	// Day-of-week steps are invalid in systemd calendar; reject early (MAP-30).
	if dow != "*" && strings.Contains(dow, "/") {
		return "", fmt.Errorf("cron day-of-week step %q is not supported in systemd calendar expressions", dow)
	}

	// dom and dow both restricted: systemd ANDs them, cron ORs them —
	// emit two expressions.
	if dom != "*" && dow != "*" {
		domOnly, err := convertDatePart(dom, month, "*")
		if err != nil {
			return "", err
		}
		dowOnly, err := convertDatePart("*", month, dow)
		if err != nil {
			return "", err
		}
		return domOnly + " " + timePart + "\n" + dowOnly + " " + timePart, nil
	}

	var datePart string
	if dom != "*" || month != "*" || dow != "*" {
		dp, err := convertDatePart(dom, month, dow)
		if err != nil {
			return "", err
		}
		datePart = dp
	}

	if datePart == "" {
		return "*-*-* " + timePart, nil
	}
	return datePart + " " + timePart, nil
}

func convertTimePart(hour, minute string) (string, error) {
	h, err := convertField(hour, 0, 23)
	if err != nil {
		return "", err
	}
	m, err := convertField(minute, 0, 59)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s:%s:00", zeroPadTime(h), zeroPadTime(m)), nil
}

// zeroPadTime pads single-digit numeric time components (not wildcards or
// expressions like 00/5).
func zeroPadTime(s string) string {
	if len(s) == 1 && s[0] >= '0' && s[0] <= '9' {
		return "0" + s
	}
	return s
}

// convertDatePart builds the date part with the weekday FIRST (D11):
// "Sun *-*-*" (weekday is a separate space-separated component) or "*-*-01".
func convertDatePart(dom, month, dow string) (string, error) {
	dateParts := []string{"*", "*", "*"}

	if month != "*" {
		m, err := convertMonth(month)
		if err != nil {
			return "", err
		}
		dateParts[1] = m
	}
	if dom != "*" {
		d, err := convertField(dom, 1, 31)
		if err != nil {
			return "", err
		}
		dateParts[2] = d
	}

	result := strings.Join(dateParts, "-")

	if dow != "*" {
		result = convertDow(dow) + " " + result
	}

	return result, nil
}

func convertField(field string, min, max int) (string, error) {
	if field == "*" {
		return "*", nil
	}

	if strings.Contains(field, "/") {
		parts := strings.SplitN(field, "/", 2)
		base := parts[0]
		step := parts[1]
		if base == "*" {
			// In cron, */5 means "every 5" starting from the beginning of the range.
			start := fmt.Sprintf("%02d", min)
			return fmt.Sprintf("%s/%s", start, step), nil
		}
		b, err := convertRange(base, min, max)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%s/%s", b, step), nil
	}

	if strings.Contains(field, ",") {
		var converted []string
		for _, part := range strings.Split(field, ",") {
			c, err := convertField(strings.TrimSpace(part), min, max)
			if err != nil {
				return "", err
			}
			converted = append(converted, c)
		}
		return strings.Join(converted, ","), nil
	}

	result, err := convertRange(field, min, max)
	if err != nil {
		return "", err
	}

	// Zero-pad single digit numeric values for day/month.
	if len(result) == 1 && result[0] >= '0' && result[0] <= '9' && min >= 1 {
		result = "0" + result
	}

	return result, nil
}

func zeroPadSingleDigit(s string, min int) string {
	if min < 1 {
		return s
	}
	if len(s) == 1 && s[0] >= '0' && s[0] <= '9' {
		return "0" + s
	}
	return s
}

// validateValue rejects out-of-range numeric values.
func validateValue(field string, min, max int) error {
	if field == "*" || field == "" {
		return nil
	}
	n, err := strconv.Atoi(field)
	if err != nil {
		return nil // names and expressions are handled elsewhere
	}
	if n < min || n > max {
		return fmt.Errorf("value %d out of range [%d, %d]", n, min, max)
	}
	return nil
}

// convertRange converts a single value or range, validating numeric bounds.
func convertRange(field string, min, max int) (string, error) {
	if strings.Contains(field, "-") {
		parts := strings.SplitN(field, "-", 2)
		if err := validateValue(parts[0], min, max); err != nil {
			return "", err
		}
		if err := validateValue(parts[1], min, max); err != nil {
			return "", err
		}
		start := zeroPadSingleDigit(parts[0], min)
		end := zeroPadSingleDigit(parts[1], min)
		return start + ".." + end, nil
	}
	if err := validateValue(field, min, max); err != nil {
		return "", err
	}
	return zeroPadSingleDigit(field, min), nil
}

func convertMonth(month string) (string, error) {
	if strings.Contains(month, "-") && !isNumeric(month) {
		// Name ranges like jan-mar.
		parts := strings.SplitN(month, "-", 2)
		start, err := monthValue(parts[0])
		if err != nil {
			return "", err
		}
		end, err := monthValue(parts[1])
		if err != nil {
			return "", err
		}
		return start + ".." + end, nil
	}
	if strings.Contains(month, ",") {
		var converted []string
		for _, part := range strings.Split(month, ",") {
			c, err := convertMonth(strings.TrimSpace(part))
			if err != nil {
				return "", err
			}
			converted = append(converted, c)
		}
		return strings.Join(converted, ","), nil
	}
	return monthValue(month)
}

func monthValue(m string) (string, error) {
	m = strings.ToLower(strings.TrimSpace(m))
	if name, ok := monthNames[m]; ok {
		return name, nil
	}
	return convertRange(m, 1, 12)
}

func isNumeric(s string) bool {
	_, err := strconv.Atoi(s)
	return err == nil
}

func convertDow(dow string) string {
	if strings.Contains(dow, ",") {
		var converted []string
		for _, part := range strings.Split(dow, ",") {
			converted = append(converted, convertSingleDow(part))
		}
		return strings.Join(converted, ",")
	}
	if strings.Contains(dow, "-") {
		parts := strings.SplitN(dow, "-", 2)
		start := convertSingleDow(parts[0])
		end := convertSingleDow(parts[1])
		return start + ".." + end
	}
	return convertSingleDow(dow)
}

func convertSingleDow(d string) string {
	d = strings.ToLower(strings.TrimSpace(d))
	if name, ok := dowNames[d]; ok {
		return name
	}
	return d
}
