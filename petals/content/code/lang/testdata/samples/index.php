<?php
namespace App\Models;
# comment
final class User extends Model {
    public ?string $name = null;
    public function hello(int $n): string {
        $text = <<<EOT
        Hi $name
        EOT;
        return "Hi {$this->name} $n" . 'it\'s';
    }
}
