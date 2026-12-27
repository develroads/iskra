//! meter answers the harness: for each byte on descriptor 3, the allocations and bytes so far on descriptor 4. It is not
//! counted in the program's lines.
use std::alloc::{GlobalAlloc, Layout, System};
use std::fs::File;
use std::io::{Read, Write};
use std::os::fd::FromRawFd;
use std::sync::atomic::{AtomicU64, Ordering::Relaxed};

struct Counted;

static CALLS: AtomicU64 = AtomicU64::new(0);
static BYTES: AtomicU64 = AtomicU64::new(0);

unsafe impl GlobalAlloc for Counted {
    unsafe fn alloc(&self, l: Layout) -> *mut u8 {
        CALLS.fetch_add(1, Relaxed);
        BYTES.fetch_add(l.size() as u64, Relaxed);
        unsafe { System.alloc(l) }
    }
    unsafe fn dealloc(&self, p: *mut u8, l: Layout) {
        unsafe { System.dealloc(p, l) }
    }
    unsafe fn realloc(&self, p: *mut u8, l: Layout, n: usize) -> *mut u8 {
        CALLS.fetch_add(1, Relaxed);
        BYTES.fetch_add(n as u64, Relaxed);
        unsafe { System.realloc(p, l, n) }
    }
}

#[global_allocator]
static COUNTED: Counted = Counted;

pub fn start() {
    if std::env::var_os("COMPARE_METER").is_none() {
        return;
    }
    let (mut ask, mut say) = unsafe { (File::from_raw_fd(3), File::from_raw_fd(4)) };
    std::thread::spawn(move || {
        let mut b = [0];
        while matches!(ask.read(&mut b), Ok(1)) {
            let _ = writeln!(say, "{} {}", CALLS.load(Relaxed), BYTES.load(Relaxed));
        }
    });
}
