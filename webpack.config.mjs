// var Encore = require('@symfony/webpack-encore')
import Encore from '@symfony/webpack-encore';
import CopyWebpackPlugin from 'copy-webpack-plugin';
import ReactRefreshWebpackPlugin from '@pmmmwh/react-refresh-webpack-plugin';

// Manually configure the runtime environment if not already configured yet by the "encore" command.
// It's useful when you use tools that rely on webpack.config.js file.
if (!Encore.isRuntimeEnvironmentConfigured()) {
  Encore.configureRuntimeEnvironment(process.env.NODE_ENV || 'dev')
}

// TODO: verify if we should be copying tinymce like this?
Encore.setOutputPath('public/build')
  .setPublicPath(process.env.WEBPACK_PUBLIC_PATH || '/build')
  .setManifestKeyPrefix('build')
  .addEntry('app', './assets/js/index.js')
  .addEntry('admin', './assets/js/admin.js')

  .addPlugin(new CopyWebpackPlugin({
    patterns: [
      { from: './assets/mediaAssets', to: 'static'},
      { from: './node_modules/tinymce',
        to: 'static/tinymce' },
    ]
  }))

  .disableSingleRuntimeChunk()
  .cleanupOutputBeforeBuild()
  .enableBuildNotifications()
  .enableSourceMaps(!Encore.isProduction())
  .configureCssLoader((options) => {
    options.modules = {
      auto: (resourcePath) => resourcePath.endsWith('.module.css')
    }
  })

  .configureDevServerOptions((options) => {
    options.devMiddleware = { writeToDisk: true };
    options.webSocketServer = { type: 'ws', options: { path: '/udoit-webpack-ws' } };
    options.client = { webSocketURL: { hostname: '0.0.0.0', pathname: '/udoit-webpack-ws', port: 0 } };
  })

  .autoProvidejQuery()

  .enableReactPreset()

  .configureLoaderRule('javascript', (rule) => {
    rule.use[0].options.envName = Encore.isProduction() ? 'production' : 'development';
  })

  .configureBabel(null, function (babelConfig) {

    babelConfig.plugins = [
      'transform-object-rest-spread',
      'transform-class-properties',
    ]
  })

if (Encore.isDevServer()) {
  Encore.addPlugin(new ReactRefreshWebpackPlugin());
}

export default await Encore.getWebpackConfig();
