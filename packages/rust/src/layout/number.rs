//! Every length is a step of 1/64 px, as in browsers. What adds, subtracts or compares lengths stays on these steps by itself; what
//! divides or multiplies goes through one of the three functions here.

use super::style::{X, Y};

/// unit cuts a length to a step, towards zero.
pub fn unit(v: f64) -> f64 {
    (v * 64.0).trunc() / 64.0
}

/// down cuts towards the start, also before it.
pub fn down(v: f64) -> f64 {
    (v * 64.0).floor() / 64.0
}

/// nearest rounds to a step.
pub fn nearest(v: f64) -> f64 {
    (v * 64.0).round() / 64.0
}

pub const EPSILON: f64 = 1e-6;

/// Pair holds a value for each axis. One that is not known is NaN.
pub type Pair = [f64; 2];

pub const UNKNOWN: f64 = f64::NAN;

pub fn known(v: f64) -> bool {
    !v.is_nan()
}

// The room of an axis is a number, or one of these.
pub const MAX_CONTENT: f64 = f64::INFINITY;
pub const MIN_CONTENT: f64 = f64::NEG_INFINITY;

pub fn definite(room: f64) -> bool {
    !room.is_infinite()
}

pub fn or(a: f64, b: f64) -> f64 {
    if known(a) { a } else { b }
}

pub fn or_zero(v: f64) -> f64 {
    or(v, 0.0)
}

/// at_most and at_least leave a value alone when the limit is not known.
pub fn at_most(v: f64, limit: f64) -> f64 {
    if limit < v { limit } else { v }
}

pub fn at_least(v: f64, limit: f64) -> f64 {
    if limit > v { limit } else { v }
}

pub fn clamp(v: f64, low: f64, high: f64) -> f64 {
    at_least(at_most(v, high), low)
}

/// larger and smaller are not known when one of the two is not. f64::max would give the other one.
pub fn larger(a: f64, b: f64) -> f64 {
    if a == MAX_CONTENT || b == MAX_CONTENT {
        MAX_CONTENT
    } else if !known(a) || !known(b) {
        UNKNOWN
    } else {
        a.max(b)
    }
}

pub fn smaller(a: f64, b: f64) -> f64 {
    -larger(-a, -b)
}

/// positive is the larger of a length and 0; one that is not known stays so.
pub fn positive(v: f64) -> f64 {
    larger(0.0, v)
}

/// Sides holds a value for both sides of each axis.
pub type Sides<T> = [[T; 2]; 2];

pub fn sum(e: &Sides<f64>) -> Pair {
    [e[X][0] + e[X][1], e[Y][0] + e[Y][1]]
}

/// mirror swaps the sides of the axes that run backwards.
pub fn mirror<T>(mut e: Sides<T>, backwards: [bool; 2]) -> Sides<T> {
    for (sides, back) in e.iter_mut().zip(backwards) {
        if back {
            sides.swap(0, 1);
        }
    }
    e
}
