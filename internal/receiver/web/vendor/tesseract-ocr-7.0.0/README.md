# Local Vietnamese OCR assets

- [Tesseract.js 7.0.0](https://github.com/naptha/tesseract.js/releases/tag/v7.0.0) provides the browser API and worker. The two scripts and their notices come from the versioned npm package.
- [Tesseract.js-core 7.0.0](https://github.com/naptha/tesseract.js-core/releases/tag/v7.0.0) provides the baseline and SIMD LSTM WebAssembly builds from the versioned npm package. The receiver serves the regular SIMD build to browsers that request the relaxed SIMD build, which lacks a floating-point function used by this model.
- [Tessdata Best 4.1.0](https://github.com/tesseract-ocr/tessdata_best/blob/4.1.0/vie.traineddata) provides the Vietnamese model (SHA-256 `b6b49293d95d0b6dbd8780174627e82c75be957b6f4ed9862155540d6b00bb45`). `vie.traineddata` here is that model with integer weights, made with `combine_tessdata -c` from Tesseract 5.3.4. It is 1.7 MB instead of 12.4 MB and runs faster on a phone. Its SHA-256 is `112f6fd1d04ab4cb0208cad9cada8de214ae33a1e4db3750ffcda69262aef0a8`.

SyncVoice embeds these files in the receiver and loads them from the QR session's origin. See the included licenses and script notices for distribution terms.
