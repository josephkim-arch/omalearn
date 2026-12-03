import os from 'node:os';
import path from 'node:path';
import { Config } from '@remotion/cli/config';
// Derived data (fonts, footage JSON) lives outside the Dropbox tree; see tools/setup.sh.
const cache = process.env.OMALEARN_VIDEO_CACHE || path.join(os.homedir(), '.cache/omalearn-video');
Config.setPublicDir(path.join(cache, 'public'));
Config.setBrowserExecutable('/usr/bin/chromium');
Config.setChromiumOpenGlRenderer('angle');
Config.setConcurrency(8);
