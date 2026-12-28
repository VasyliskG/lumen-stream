const path = require('node:path');
const { getDefaultConfig } = require('expo/metro-config');

const config = getDefaultConfig(__dirname);

// The texts are shared with the site. Their packages come from this folder: the ones of
// the site may be missing or have other versions.
const site = path.resolve(__dirname, '../frontend');
config.watchFolders = [path.join(site, 'src/i18n')];
config.resolver.resolveRequest = (context, name, platform) => {
  const isShared = context.originModulePath.startsWith(site) && !name.startsWith('.');
  const origin = isShared ? path.join(__dirname, 'package.json') : context.originModulePath;
  return context.resolveRequest({ ...context, originModulePath: origin }, name, platform);
};

module.exports = config;
