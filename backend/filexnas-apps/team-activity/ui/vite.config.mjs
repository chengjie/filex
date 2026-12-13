import { defineConfig } from '../../../../web/node_modules/vite/dist/node/index.js';
import { fileURLToPath } from 'node:url';
export default defineConfig({root:fileURLToPath(new URL('.',import.meta.url)),base:'./',build:{target:'esnext',outDir:process.env.FILEXNAS_UI_OUT,emptyOutDir:true},resolve:{alias:{}}});
