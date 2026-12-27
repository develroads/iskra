package ui

import "strconv"

// AppendBytes appends n bytes for a person: "812 B", "12.3 KiB", "4.0 MiB", "1.2 GiB" (binary units, one decimal
// under 100, none above; always rounded down: an amount done is never shown larger than it is).
func AppendBytes(b []byte, n int64) []byte {
	if n < 1024 {
		b = strconv.AppendInt(b, n, 10)
		return append(b, " B"...)
	}
	const units = "KMGTPE"
	u := 0
	v := n
	// tenths of the unit, by integers: v*10/1024 at each step
	for v >= 1024*1024 && u < len(units)-1 {
		v /= 1024
		u++
	}
	t := v * 10 / 1024 // tenths
	b = strconv.AppendInt(b, t/10, 10)
	if t < 1000 {
		b = append(b, '.', byte('0'+t%10))
	}
	return append(b, ' ', units[u], 'i', 'B')
}

// AppendCount appends n in groups of three parted by a space ("12 345").
func AppendCount(b []byte, n int64) []byte {
	u := uint64(n)
	if n < 0 {
		b = append(b, '-')
		u = -u // MinInt64's magnitude too
	}
	var d [20]byte
	s := strconv.AppendUint(d[:0], u, 10)
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b = append(b, ' ')
		}
		b = append(b, c)
	}
	return b
}

// AppendDuration appends ns for a person: "41 ms", "1.2 s", "12 s", "3m05s", "1h02m", "9d04h".
func AppendDuration(b []byte, ns int64) []byte {
	ms := max(ns, 0) / 1e6
	switch {
	case ms < 1000:
		b = strconv.AppendInt(b, ms, 10)
		return append(b, " ms"...)
	case ms < 10000:
		b = strconv.AppendInt(b, ms/1000, 10)
		b = append(b, '.', byte('0'+ms/100%10))
		return append(b, " s"...)
	}
	s := ms / 1000
	switch {
	case s < 60:
		b = strconv.AppendInt(b, s, 10)
		return append(b, " s"...)
	case s < 3600:
		b = strconv.AppendInt(b, s/60, 10)
		b = append(b, 'm', byte('0'+s%60/10), byte('0'+s%10), 's')
		return b
	}
	if h := s / 3600 % 24; s >= 24*3600 {
		b = strconv.AppendInt(b, s/(24*3600), 10)
		return append(b, 'd', byte('0'+h/10), byte('0'+h%10), 'h')
	}
	b = strconv.AppendInt(b, s/3600, 10)
	m := s / 60 % 60
	return append(b, 'h', byte('0'+m/10), byte('0'+m%10), 'm')
}
