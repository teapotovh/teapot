require ["variables", "fileinto", "envelope", "subaddress", "mailbox"];

if anyof(
  header :matches "X-Spam-Status" "Yes,*",
  header :contains "X-Spam" "Yes"
) {
  fileinto "Junk";
  stop;
}

if envelope :matches :detail "to" "*" {
  set :lower :upperfirst "category" "${1}";
  fileinto :create "Sorted/${category}";
}