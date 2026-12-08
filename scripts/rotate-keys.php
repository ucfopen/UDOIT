<?php

// decrypt encrypted data (e.g. API keys) using $encodedKey
function decryptKey($encodedKey, $encrypted) {
    $key = base64_decode($encodedKey);
    $decoded = base64_decode($encrypted);
    $nonce   = mb_substr($decoded, 0, SODIUM_CRYPTO_SECRETBOX_NONCEBYTES, '8bit');
    $encrypted_text = mb_substr($decoded, SODIUM_CRYPTO_SECRETBOX_NONCEBYTES, NULL, '8bit');

    $decrypted = sodium_crypto_secretbox_open($encrypted_text, $nonce, $key);

    return $decrypted;
}

// encrypt raw data (e.g. API keys) using $encodedKey
function encryptKey($encodedKey, $data) {
        $key = base64_decode($encodedKey);
        $nonce = random_bytes(SODIUM_CRYPTO_SECRETBOX_NONCEBYTES);
        $encrypted_data = sodium_crypto_secretbox($data, $nonce, $key);

        $final = base64_encode($nonce . $encrypted_data);

        return $final;
}

function printManualEncodeKeyInstructions($newEncodeKey) {
    echo "Please save this key into your .env file now!\n";
    echo "If not, UDOIT will not be able to properly decode your keys when you run this script.\n";

    echo "You can copy and paste the following 3 lines into your .env file if you do not have a DATABASE_ENCODE_KEY field,\n";
    echo "or alternatively, update DATABASE_ENCODE_KEY to use the new encode key:\n\n";
    echo "###> database encode key ###\nDATABASE_ENCODE_KEY=\"" . $newEncodeKey . "\"\n###> database encode key ###\n\n\n";
}

// create a base64-encoded key using sodium (should usually be 44 characters long)
function createKey() {
    $key = sodium_crypto_secretbox_keygen();
    $final = base64_encode($key);

    return $final;
}

// modify an env file to include the new key
function updateEnvFile($envFile, $newKey) {
    $envContent = file_get_contents($envFile);
    $keyPattern = '/^DATABASE_ENCODE_KEY=(?:(?:"(?:[^"\\\\\r\n]|\\\\[^\r\n])*"|\'[^\'\r\n]*\')(?=[ \t]*(?:#|\r?$))|[^\r\n]*?(?=[ \t]+#|[ \t]*\r?$))/m';

    // if DATABASE_ENCODE_KEY doesn't exist, then create the line and set it to the new key
    if (!preg_match($keyPattern, $envContent)) {
        $envContent .= "\nDATABASE_ENCODE_KEY=\"" . $newKey . "\"\n";
    }
    // otherwise, just replace DATABASE_ENCODE_KEY
    else {
        $envContent = preg_replace($keyPattern, 'DATABASE_ENCODE_KEY="' . $newKey . '"', $envContent);
    }

    file_put_contents($envFile, $envContent);

    print("Updated $envFile with new key.\n");
}

function replaceKey($oldEncodedKey, $newEncodedKey, $table, $host, $username, $password, $database, $port) {
    // for the table "users", the column we want to change is called "api_key",
    // while in "institution" its called "api_client_secret"
    $keyColumn = ($table == "users") ? "api_key" : "api_client_secret";

    $dsn = "mysql:host=$host;port=$port;dbname=$database;charset=utf8mb4";
    try {
        $pdo = new PDO($dsn, $username, $password, [
            PDO::ATTR_ERRMODE => PDO::ERRMODE_EXCEPTION,
            PDO::ATTR_DEFAULT_FETCH_MODE => PDO::FETCH_ASSOC,
        ]);

        $pdo->beginTransaction();

        $sql_select = "SELECT * FROM $table";
        $stmt = $pdo->query($sql_select);
        $rows = $stmt->fetchAll();

        if (count($rows) > 0) {
            foreach ($rows as $row) {
                if (!empty($row[$keyColumn])) {
                    print("\n_______\n\n");
                    print_r($row);

                    print("* Old " . $keyColumn . ": " . $row[$keyColumn] . "\n");

                    try {
                        $decryptedKey = decryptKey($oldEncodedKey, $row[$keyColumn]);
                    } catch (SodiumException $e) {
                        echo "\nAn error occurred when trying to decrypt the key! The decryption key you entered might be incorrect. Ensure it is a base64-encoded string (usually 44 characters long).\n";
                        $decryptedKey = null;
                    }

                    if (empty($decryptedKey)) {
                        print("\nFailed to decrypt! The key in the database may not be encrypted, or the decryption key you entered is incorrect. Skipping...\n");
                        continue;
                    }
                    print("\n* Decrypted " . $keyColumn . ": " . $decryptedKey . "\n\n");

                    $encryptedKey = encryptKey($newEncodedKey, $decryptedKey);
                    print("* New " . $keyColumn . ": " . $encryptedKey . "\n");

                    print("\n* Sanity Check (Decryption using new database key): " . decryptKey($newEncodedKey, $encryptedKey) . "\n");

                    print("_______\n\n");

                    $sql_update = "UPDATE $table SET $keyColumn = :encryptedKey WHERE id = :id";
                    // echo "\n" . $sql_update . "\n";

                    $updateStmt = $pdo->prepare($sql_update);
                    $updateStmt->execute([
                        ':encryptedKey' => $encryptedKey,
                        ':id' => $row['id'],
                    ]);
                } else {
                    print("\nNo key found! Skipping...\n");
                }
            }
        }

        $valid = false;
        while ($valid == false) {
            $in = readline("\nFinished modifying " . $table . ". Commit changes? (Y/n) ");

            switch ($in) {
                case "Y":
                case "y":
                    echo "\nCommitting changes to your database...\n";
                    $pdo->commit();
                    $valid = true;
                    break;
                case "N":
                case "n":
                    $pdo->rollBack();
                    echo "\nNo changes have been made to your database.\n";
                    $valid = true;
                    break;
                default:
                    echo "\nUnknown option!\n";
                    break;
            }
        }

        $pdo = null;
    } catch (Exception $e) {
        print("Error: " . $e->getMessage() . "\n");
        return array();
    }
}

// database variables
$host;
$username;
$password;
$database;
$port;

$valid = false;
while ($valid == false) {
    // if running makefile and docker, we should have the HOST_ADDR env variable set to the ip address of the udoit-db container
    if (!empty($argv[1])) {
        $host = $argv[1];
    }
    else {
        $host = null;
    }

    if (empty($host)) {
        $host = readline("Enter IP address of the UDOIT database: ");
    }
    else {
        echo "\nFound IP address of udoit-db container: " . $host . "\n";
    }

    $username = readline('Enter admin username of UDOIT database (default is "root"): ');
    if (empty($username)) {
        $username = "root";
    }

    $password = readline('Enter admin password of UDOIT database (default is "root"): ');
    if (empty($password)) {
        $password = "root";
    }

    $database = readline('Enter database name (default is "udoit"): ');
    if (empty($database)) {
        $database = "udoit";
    }

    $port = readline('Enter UDOIT database port (default is "3306"): ');
    if (empty($port)) {
        $port = 3306;
    }

    echo "\n****************";
    echo "\nIP Address: " . $host;
    echo "\nUsername:   " . $username;
    echo "\nPassword:   " . $password;
    echo "\nDatabase:   " . $database;
    echo "\nPort:       " . $port;
    echo "\n****************\n\n";


    $in = readline("Is the database information correct? (Y/n): ");
    switch ($in) {
        case 'Y':
        case 'y':
            try {
                // test the database connection
                $dbTest = new PDO("mysql:host=$host;port=$port;dbname=$database;charset=utf8mb4", $username, $password);
                echo "\nSuccessfully connected to database!\n";
                $dbTest = null;
                $valid = true;
            }
            catch (PDOException $e) {
                echo "\nUnable to connect to database: " . $e->getMessage() . "\n\n";
                $valid = false;
            }
            break;
        default:
            $host = null;
            break;
    }
    
}

$valid = false;
while ($valid == false) {
    $oldEncodeKey = readline("Enter old encryption key: ");

    echo "\nEntered: \n" . $oldEncodeKey . "\n";
    $in = readline("\nAre you sure this is correct? Make ABSOLUTELY sure it is, otherwise your keys may be lost forever! (Y/n) ");
    
    switch ($in) {
        case "Y":
        case "y":
            $valid = true;
            break;
        default:
            break;
    }
}

$newEncodeKey = createKey();

// creating new key to replace old one that was previously hardcoded...
echo "\n****************";
echo "\nCREATED NEW KEY:\n";
echo $newEncodeKey;
echo "\n****************\n\n";

// $keyFile = fopen("key.txt", "w") or die("Unable to write key to file!");
// fwrite($keyFile, $newEncodeKey);
// fclose($keyFile);

// ask if we should automatically update the .env file
$updateEnv = readline("Would you like to automatically update the .env file? (Y/n): ");
if (strtolower($updateEnv) === 'y') {
    if (!empty($argv[2])) {
        $envFile = $argv[2];
    }
    else {
        // keep asking until we get a valid file path
        while (empty($envFile) || !file_exists($envFile)) {
            // prompt user for env file location
            $envFile = readline("Please enter the path to your .env file (default is .env): ");
            if (strtolower($envFile) === '') {
                $envFile = ".env";
            }

            if (!file_exists($envFile)) {
                echo "\nFile does not exist. Please try again. Otherwise, leave the prompt empty to skip updating the .env file automatically.\n";
                if (strtolower($envFile) === '') {
                    $envFile = null;
                    break;
                }
            }
        }
    }

    // check if file exists
    if (!file_exists($envFile)) {
        echo "\nUnable to find file: $envFile\n";
        printManualEncodeKeyInstructions($newEncodeKey);
    }
    else {
        echo "\nFound .env file: $envFile\n";
        updateEnvFile($envFile, $newEncodeKey);
    }
    
}
else {
    printManualEncodeKeyInstructions($newEncodeKey);
}

$valid = false;
while ($valid == false) {
    $in = readline("Please paste the new key to verify: ");
    if ($in === $newEncodeKey) {
        $valid = true;
    }
    else {
        echo "\nThe keys do not match. Please try again.\n";
    }
}

if (!empty($oldEncodeKey) && !empty($newEncodeKey)) {
    echo "\n****************************";
    echo "\nWORKING ON institution TABLE";
    echo "\n****************************\n";
    replaceKey($oldEncodeKey, $newEncodeKey, "institution", $host, $username, $password, $database, $port);

    echo "\n**********************";
    echo "\nWORKING ON users TABLE";
    echo "\n**********************\n";
    replaceKey($oldEncodeKey, $newEncodeKey, "users", $host, $username, $password, $database, $port);
}


?>
