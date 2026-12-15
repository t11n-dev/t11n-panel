package agent

import (
	"bufio"
	"os"
	"strconv"
	"strings"

	"t11n/panel/internal/validate"
)

func validateName(n string) error { return validate.Name(n) }
func itoa(n int) string           { return strconv.Itoa(n) }

// systemUsers lists accounts that make sense to run a cron job as.
func systemUsers() []string {
	f, err := os.Open("/etc/passwd")
	if err != nil {
		return []string{"root"}
	}
	defer f.Close()
	var res []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		p := strings.Split(sc.Text(), ":")
		if len(p) < 7 {
			continue
		}
		uid, _ := strconv.Atoi(p[2])
		if uid == 0 || (uid >= 1000 && uid < 60000) || p[0] == "www-data" ||
			strings.HasPrefix(p[0], "app-") || strings.HasPrefix(p[0], "site-") {
			res = append(res, p[0])
		}
	}
	return res
}
