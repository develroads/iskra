package main

import (
	"math/rand/v2"
	"strconv"
	"time"
)

// Demo is made-up processes, the same at every run: it knows no real one, and what it stops is its own. Each Read is a step of
// two seconds.
type Demo struct {
	r    *rand.Rand
	rows []Proc
	next int
	step int
}

// NewDemo is n processes or so.
func NewDemo(n int) *Demo {
	d := &Demo{r: rand.New(rand.NewPCG(1, 2)), next: 300}
	d.rows = append(d.rows, Proc{PID: 1, Start: demoStart.Add(-9 * 24 * time.Hour), Name: "init", User: "root", State: "sleeping", Mem: 12 << 20})
	for len(d.rows) < n {
		d.add(demoStart.Add(-time.Duration(d.r.IntN(8*24*3600)) * time.Second))
	}
	return d
}

var demoStart = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

var demoKinds = []struct {
	name, user, args string
	cpu, mem         int
}{
	{"postgres", "postgres", "/usr/lib/postgresql/18/bin/postgres -D /var/lib/postgresql/18/main -c config_file=/etc/postgresql/18/main/postgresql.conf", 90, 210},
	{"node", "ana", "node --max-old-space-size=4096 server.js --port 8080 --log-level=debug", 380, 420},
	{"zest", "ana", "zest dev", 640, 96},
	{"go", "ana", "go test ./...", 900, 180},
	{"sshd", "root", "sshd: ana [priv]", 0, 8},
	{"cron", "root", "/usr/sbin/cron -f", 0, 3},
	{"バックアップ", "root", "/opt/backup/バックアップ --every 1h --to s3://backups", 40, 64},
	{"nginx", "www", "nginx: worker process", 30, 24},
	{"zsh", "ana", "-zsh", 0, 6},
	{"redis-server", "redis", "/usr/bin/redis-server 127.0.0.1:6379", 12, 48},
}

func (d *Demo) add(start time.Time) {
	k := &demoKinds[d.r.IntN(len(demoKinds))]
	d.next += 1 + d.r.IntN(9)
	d.rows = append(d.rows, Proc{PID: d.next, PPID: 1, Start: start, Name: k.name, User: k.user, State: "sleeping", Mem: int64(k.mem) << 20})
}

func (d *Demo) kind(name string) (cpu int, args string) {
	for _, k := range demoKinds {
		if k.name == name {
			return k.cpu, k.args
		}
	}
	return 0, "/sbin/init"
}

// Now is the time of the last step.
func (d *Demo) Now() time.Time { return demoStart.Add(time.Duration(d.step) * 2 * time.Second) }

// Read is the next step: loads that differ, and now and then one that ends or begins.
func (d *Demo) Read(dst []Proc) ([]Proc, error) {
	if d.step++; d.step > 1 {
		if i := 1 + d.r.IntN(len(d.rows)); i < len(d.rows) && len(d.rows) > 8 {
			d.rows = append(d.rows[:i], d.rows[i+1:]...)
		}
		d.add(d.Now())
	}
	for i := range d.rows {
		p := &d.rows[i]
		cpu, _ := d.kind(p.Name)
		p.CPU, p.State = 0, "sleeping"
		if cpu > 0 {
			p.CPU = int64(d.r.IntN(cpu * 2))
		}
		if p.CPU > 300 {
			p.State = "running"
		}
		p.Mem += int64(d.r.IntN(64)) << 10
	}
	return append(dst, d.rows...), nil
}

// Command is what its kind is run by.
func (d *Demo) Command(p *Proc) string {
	_, args := d.kind(p.Name)
	return args + " # demo " + strconv.Itoa(p.PID)
}

// Stop takes p from the made-up ones.
func (d *Demo) Stop(p *Proc) error {
	for i := range d.rows {
		if d.rows[i].same(p) {
			d.rows = append(d.rows[:i], d.rows[i+1:]...)
			return nil
		}
	}
	return ErrGone
}
