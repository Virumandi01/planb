# local-manager
Checks the ports that are used and what for used , by which system used etc....

# Updating things 
  
 a naming for all the files you hosting for you convinent 



# for pc : W i n d o w s   this command 
cd to planb folder (check using pwd)


go build -buildvcs=false -o planb.exe .\cmd\planb 
to buid the code and then to run 

cd to planb
then this 
.\planb.exe open

only for the pc win


# for mac os  : M A C  Apple Silicon , M - Series chip

cd into the planb folder 

## to make the pakage 

$env:GOOS="darwin"; $env:GOARCH="arm64"; go build -buildvcs=false -o planb-mac .\cmd\planb

run :
chmod +x ~/planb-mac
~/planb-mac open


# for L I N U X :


$env:GOOS="linux"; $env:GOARCH="amd64"; go build -buildvcs=false -o planb-linux .\cmd\planb
run :
chmod +x ~/planb-linux
~/planb-linux open



back to windows if compiled and build in the windows


## important to run this 



Remove-Item Env:GOOS, Env:GOARCH
