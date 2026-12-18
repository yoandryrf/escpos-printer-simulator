<?php
// Generates synthetic ESC/POS fixtures with mike42/escpos-php.
// Usage: php testdata/gen/php/gen.php testdata/synthetic
require __DIR__ . '/vendor/autoload.php';

use Mike42\Escpos\EscposImage;
use Mike42\Escpos\Printer;
use Mike42\Escpos\PrintConnectors\FilePrintConnector;

$out = $argv[1];

/**
 * Runs $fn against a printer that writes to $path, then closes it.
 */
function job(string $path, callable $fn): void
{
    $p = new Printer(new FilePrintConnector($path));
    $fn($p);
    $p->close();
    echo "wrote $path\n";
}

job("$out/php-styles.bin", function (Printer $p) {
    $p->text("Normal\n");
    $p->setEmphasis(true); $p->text("Bold\n"); $p->setEmphasis(false);
    $p->setUnderline(Printer::UNDERLINE_SINGLE); $p->text("Underline\n"); $p->setUnderline(Printer::UNDERLINE_NONE);
    $p->setDoubleStrike(true); $p->text("Double strike\n"); $p->setDoubleStrike(false);
    $p->setReverseColors(true); $p->text("Reverse\n"); $p->setReverseColors(false);
    $p->setFont(Printer::FONT_B); $p->text("Font B line\n"); $p->setFont(Printer::FONT_A);
    $p->setTextSize(2, 2); $p->text("Size 2x2\n"); $p->setTextSize(1, 1);
    $p->selectPrintMode(Printer::MODE_DOUBLE_WIDTH | Printer::MODE_EMPHASIZED); $p->text("Mode DW+E\n"); $p->selectPrintMode();
    $p->setJustification(Printer::JUSTIFY_CENTER); $p->text("Centered\n");
    $p->setJustification(Printer::JUSTIFY_RIGHT); $p->text("Right\n");
    $p->setJustification(Printer::JUSTIFY_LEFT);
    $p->setLineSpacing(50); $p->text("Spacing 50\n"); $p->setLineSpacing();
    $p->text("Col1\tCol2\tCol3\n");
    $p->feed(2);
    $p->cut();
});

job("$out/php-barcodes.bin", function (Printer $p) {
    $p->setBarcodeHeight(60);
    $p->setBarcodeWidth(2);
    $p->setBarcodeTextPosition(Printer::BARCODE_TEXT_BELOW);
    $codes = [
        [Printer::BARCODE_UPCA, "012345678905"], [Printer::BARCODE_JAN13, "4006381333931"],
        [Printer::BARCODE_JAN8, "73513537"], [Printer::BARCODE_CODE39, "ABC-123"],
        [Printer::BARCODE_ITF, "12345678"], [Printer::BARCODE_CODABAR, "A40156B"],
        [Printer::BARCODE_CODE93, "CODE93"], [Printer::BARCODE_CODE128, "{BHello-128"],
    ];
    foreach ($codes as [$type, $data]) {
        $p->text("$data\n");
        $p->barcode($data, $type);
        $p->feed();
    }
    $p->cut(Printer::CUT_PARTIAL);
});

job("$out/php-qr.bin", function (Printer $p) {
    $p->setJustification(Printer::JUSTIFY_CENTER);
    $p->qrCode("https://example.com/receipt/123", Printer::QR_ECLEVEL_M, 6);
    $p->feed();
    $p->qrCode("small", Printer::QR_ECLEVEL_L, 3);
    $p->cut();
});

job("$out/php-events.bin", function (Printer $p) {
    $p->text("Drawer and feeds\n");
    $p->pulse(0, 120, 240);
    $p->pulse(1);
    $p->feed(3);
    $p->cut(Printer::CUT_FULL, 4);
});

job("$out/php-charset.bin", function (Printer $p) {
    $p->selectCharacterTable(19);
    $p->getPrintConnector()->write("Precio: 5\xD5 Ni\xA4o\n");
    $p->selectCharacterTable(16);
    $p->getPrintConnector()->write("Caf\xE9 \x80\n");
    $p->cut();
});

$logo = sys_get_temp_dir() . '/printersim-logo.png';
$im = imagecreatetruecolor(200, 80);
imagefill($im, 0, 0, imagecolorallocate($im, 255, 255, 255));
$black = imagecolorallocate($im, 0, 0, 0);
imagesetthickness($im, 4);
imagerectangle($im, 2, 2, 197, 77, $black);
imagefilledellipse($im, 45, 40, 50, 50, $black);
imagestring($im, 5, 90, 30, "LOGO", $black);
imagepng($im, $logo);
$img = EscposImage::load($logo);
job("$out/php-raster.bin", fn (Printer $p) => $p->bitImage($img));
job("$out/php-graphics.bin", fn (Printer $p) => $p->graphics($img));
job("$out/php-column.bin", fn (Printer $p) => $p->bitImageColumnFormat($img));
