# Athena Turkish Pocket TTS model bundle

The model bundle is hosted at `https://gitlab.com/projathena/athena/-/raw/main/voices`. The GitLab folder has the model and tokenizer files at its root, with reference WAV files in `voices/voices/`. This matches the paths in `manifest.json` and Athena's downloader.

The complete folder is about 140 MB. The five ONNX files are the model weights. The remaining files are the tokenizer vocabulary, token scores, two reference WAV files, and the SHA-256 manifest. The GitLab repository also has `.gitkeep` placeholders, which the downloader ignores.

The hosted WAV filenames are correct, but their current contents do not match the WAV hashes and sizes in the hosted manifest. Replace the GitLab `voices/manifest.json` with the manifest in the local `athena-pocket-tts-tr-v1` folder before downloading in Athena. The local package includes the exact hosted WAV files and their corrected SHA-256 values.

Athena downloads public GitLab Raw URLs and does not authenticate to private GitLab projects.
