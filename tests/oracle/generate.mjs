// Writes tests/cases/*.json: the operations with the answers of the official web core. With --check it compares instead.
import {isMainThread, Worker} from 'node:worker_threads';
// Deep cases need more stack than the main thread of Node has.
if (isMainThread) new Worker(new URL(import.meta.url), {argv: process.argv.slice(2), resourceLimits: {stackSizeMb: 200}}).on('exit', code => { process.exitCode = code; });
else await import('./write.mjs');
