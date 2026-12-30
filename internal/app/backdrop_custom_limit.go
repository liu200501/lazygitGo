package app

// effectCheckMemory is how much memory compiling an effect may take, in bytes.
// limitEffectCheck keeps this process, which does nothing else, to it: one that
// wants more ends, and counts as a crash of the compiler.
const effectCheckMemory = 1 << 30
